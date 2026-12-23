import { execFile } from 'child_process'
import fs from 'fs'
import { chunkDocumentFile, getIndexerBinaryPath, hybridSearch, isNativeIndexerAvailable, parseChunkLines, parseScoreLines } from './index'

jest.mock('child_process', () => ({ execFile: jest.fn() }))

const mockedExecFile = execFile as unknown as jest.Mock

const mockExecSuccess = (stdout: string) => {
    mockedExecFile.mockImplementation((_bin, _args, _opts, callback) => callback(null, stdout, ''))
}

describe('native indexer client', () => {
    beforeEach(() => {
        jest.resetAllMocks()
        jest.spyOn(fs, 'existsSync').mockReturnValue(true)
    })

    afterEach(() => {
        jest.restoreAllMocks()
    })

    it('resolves the binary from ARUS_INDEXER_BIN first', () => {
        const original = process.env.ARUS_INDEXER_BIN
        process.env.ARUS_INDEXER_BIN = 'C:\\custom\\arus-index.exe'
        const exists = jest.spyOn(fs, 'existsSync').mockImplementation((p) => p === 'C:\\custom\\arus-index.exe')
        expect(getIndexerBinaryPath()).toBe('C:\\custom\\arus-index.exe')
        exists.mockRestore()
        if (original === undefined) delete process.env.ARUS_INDEXER_BIN
        else process.env.ARUS_INDEXER_BIN = original
    })

    it('reports availability based on the binary path', () => {
        jest.spyOn(fs, 'existsSync').mockReturnValue(true)
        expect(isNativeIndexerAvailable()).toBe(true)
        jest.spyOn(fs, 'existsSync').mockReturnValue(false)
        expect(isNativeIndexerAvailable()).toBe(false)
    })

    it('parses score lines and skips malformed rows', () => {
        const parsed = parseScoreLines('0.9123\tdoc-1\n0.5\tdoc-2\nnot-a-score\n0.25\tdoc-3\n')
        expect(parsed).toEqual([
            { id: 'doc-1', score: 0.9123 },
            { id: 'doc-2', score: 0.5 },
            { id: 'doc-3', score: 0.25 }
        ])
    })

    it('parses chunk lines and unescapes newlines', () => {
        const parsed = parseChunkLines('chunk-0001\tline1\\nline2\nchunk-0002\tlast')
        expect(parsed).toEqual([
            { id: 'chunk-0001', text: 'line1\nline2' },
            { id: 'chunk-0002', text: 'last' }
        ])
    })

    it('runs hybrid search with the expected arguments', async () => {
        mockExecSuccess('0.9\tdoc-1\n0.4\tdoc-2\n')
        const results = await hybridSearch({ indexFile: 'idx.arus', vector: [0.1, 0.2], text: 'hello world', top: 3 })
        expect(results).toEqual([
            { id: 'doc-1', score: 0.9 },
            { id: 'doc-2', score: 0.4 }
        ])
        expect(mockedExecFile).toHaveBeenCalledTimes(1)
        const [bin, args, options] = mockedExecFile.mock.calls[0]
        expect(bin).toContain('arus-index')
        expect(args).toEqual(['hybrid', '--index', 'idx.arus', '--vector', '0.1,0.2', '--text', 'hello world', '--top', '3'])
        expect(options).toMatchObject({ timeout: 30000, windowsHide: true })
    })

    it('runs chunking with default limits', async () => {
        mockExecSuccess('chunk-0001\tabc\n')
        const chunks = await chunkDocumentFile({ filePath: 'doc.md' })
        expect(chunks).toEqual([{ id: 'chunk-0001', text: 'abc' }])
        const [, args] = mockedExecFile.mock.calls[0]
        expect(args).toEqual(['chunk', '--input', 'doc.md', '--max-tokens', '400', '--overlap-tokens', '40'])
    })

    it('wraps execution failures in an InternalArusError', async () => {
        mockedExecFile.mockImplementation((_bin, _args, _opts, callback) => callback(new Error('boom'), '', 'stderr detail'))
        await expect(hybridSearch({ indexFile: 'idx.arus', vector: [1], text: 'x' })).rejects.toThrow('Native indexer failed: stderr detail')
    })

    it('rejects with a clear error when the binary is missing', async () => {
        jest.spyOn(fs, 'existsSync').mockReturnValue(false)
        await expect(hybridSearch({ indexFile: 'idx.arus', vector: [1], text: 'x' })).rejects.toThrow('Native indexer binary not found')
    })
})
