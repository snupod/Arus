import { execFile } from 'child_process'
import fs from 'fs'
import path from 'path'
import { StatusCodes } from 'http-status-codes'
import { InternalArusError } from '../../errors/internalArusError'
import { getErrorMessage } from '../../errors/utils'

/**
 * Client for the native Rust retrieval core (`services/indexer`, binary
 * `arus-index`). The binary is optional: callers can check
 * `isNativeIndexerAvailable()` and fall back to the pure JS path.
 */
const EXEC_TIMEOUT_MS = 30000

export interface HybridSearchResult {
    id: string
    score: number
}

export interface TextChunk {
    id: string
    text: string
}

export const getIndexerBinaryCandidates = (): string[] => {
    const exe = process.platform === 'win32' ? 'arus-index.exe' : 'arus-index'
    return [
        process.env.ARUS_INDEXER_BIN ?? '',
        path.resolve(process.cwd(), 'services/indexer/target/release', exe),
        path.resolve(process.cwd(), '../../services/indexer/target/release', exe)
    ].filter(Boolean)
}

export const getIndexerBinaryPath = (): string | undefined => getIndexerBinaryCandidates().find((candidate) => fs.existsSync(candidate))

export const isNativeIndexerAvailable = (): boolean => Boolean(getIndexerBinaryPath())

const runIndexer = (args: string[]): Promise<string> =>
    new Promise((resolve, reject) => {
        const binary = getIndexerBinaryPath()
        if (!binary) {
            reject(new InternalArusError(StatusCodes.SERVICE_UNAVAILABLE, 'Native indexer binary not found'))
            return
        }
        execFile(binary, args, { timeout: EXEC_TIMEOUT_MS, windowsHide: true }, (error, stdout, stderr) => {
            if (error) {
                reject(new InternalArusError(StatusCodes.INTERNAL_SERVER_ERROR, `Native indexer failed: ${stderr || getErrorMessage(error)}`))
                return
            }
            resolve(stdout)
        })
    })

export const parseScoreLines = (stdout: string): HybridSearchResult[] =>
    stdout
        .split(/\r?\n/)
        .filter((line) => line.trim())
        .map((line) => {
            const [score, ...idParts] = line.split('\t')
            return { id: idParts.join('\t'), score: Number(score) }
        })
        .filter((result) => result.id && Number.isFinite(result.score))

export const parseChunkLines = (stdout: string): TextChunk[] =>
    stdout
        .split(/\r?\n/)
        .filter((line) => line.trim())
        .map((line) => {
            const tab = line.indexOf('\t')
            if (tab < 0) return undefined
            return { id: line.slice(0, tab), text: line.slice(tab + 1).replace(/\\n/g, '\n') }
        })
        .filter((chunk): chunk is TextChunk => Boolean(chunk))

export const hybridSearch = async (params: { indexFile: string; vector: number[]; text: string; top?: number }): Promise<HybridSearchResult[]> => {
    const stdout = await runIndexer([
        'hybrid',
        '--index',
        params.indexFile,
        '--vector',
        params.vector.join(','),
        '--text',
        params.text,
        '--top',
        String(params.top ?? 5)
    ])
    return parseScoreLines(stdout)
}

export const chunkDocumentFile = async (params: { filePath: string; maxTokens?: number; overlapTokens?: number }): Promise<TextChunk[]> => {
    const stdout = await runIndexer([
        'chunk',
        '--input',
        params.filePath,
        '--max-tokens',
        String(params.maxTokens ?? 400),
        '--overlap-tokens',
        String(params.overlapTokens ?? 40)
    ])
    return parseChunkLines(stdout)
}
