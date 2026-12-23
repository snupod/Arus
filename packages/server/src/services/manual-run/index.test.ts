/**
 * Unit tests for the in-memory manual-run registry.
 * Uses a mocked clock so the 30-minute expiry can be tested without waiting.
 */

import manualRunService, { MANUAL_RUN_REQUIRED_MESSAGE, MANUAL_RUN_TTL_MS } from './index'

const MINUTE = 60 * 1000
const FLOW_ID = 'flow-1'

describe('manual-run service', () => {
    let now: number
    let nowSpy: jest.SpyInstance

    const advance = (ms: number) => {
        now += ms
    }

    beforeEach(() => {
        now = 1_700_000_000_000
        nowSpy = jest.spyOn(Date, 'now').mockImplementation(() => now)
        manualRunService.clearAllManualRuns()
    })

    afterEach(() => {
        manualRunService.clearAllManualRuns()
        nowSpy.mockRestore()
    })

    it('exposes a 30 minute TTL and the rejection message', () => {
        expect(MANUAL_RUN_TTL_MS).toBe(30 * MINUTE)
        expect(MANUAL_RUN_REQUIRED_MESSAGE).toBe('Flow is not running. Start a manual run or publish the flow.')
    })

    it('is inactive before a run is started', () => {
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
        expect(manualRunService.canRunChatflow({ id: FLOW_ID, isPublic: false })).toBe(false)
        expect(manualRunService.canRunChatflow({ id: FLOW_ID })).toBe(false)
        expect(manualRunService.canRunChatflow({ id: FLOW_ID, isPublic: null })).toBe(false)
    })

    it('becomes active after start and inactive after stop', () => {
        manualRunService.startManualRun(FLOW_ID)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(true)
        expect(manualRunService.canRunChatflow({ id: FLOW_ID, isPublic: false })).toBe(true)

        expect(manualRunService.stopManualRun(FLOW_ID)).toBe(true)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
        expect(manualRunService.stopManualRun(FLOW_ID)).toBe(false)
    })

    it('keeps separate state per flow', () => {
        manualRunService.startManualRun(FLOW_ID)
        expect(manualRunService.isManualRunActive('flow-2')).toBe(false)
        manualRunService.startManualRun('flow-2')
        manualRunService.stopManualRun(FLOW_ID)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
        expect(manualRunService.isManualRunActive('flow-2')).toBe(true)
    })

    it('allows public flows without a manual run', () => {
        expect(manualRunService.canRunChatflow({ id: FLOW_ID, isPublic: true })).toBe(true)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
    })

    it('expires after 30 minutes without activity', () => {
        manualRunService.startManualRun(FLOW_ID)
        advance(29 * MINUTE)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(true)
        advance(1 * MINUTE)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
        expect(manualRunService.canRunChatflow({ id: FLOW_ID, isPublic: false })).toBe(false)
    })

    it('recorded activity extends the expiry window', () => {
        manualRunService.startManualRun(FLOW_ID)
        advance(20 * MINUTE)
        manualRunService.recordManualRunActivity(FLOW_ID)
        advance(25 * MINUTE) // 45 min after start, 25 min after last activity
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(true)
        advance(5 * MINUTE) // 30 min after last activity
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
    })

    it('does not revive an expired run when activity is recorded', () => {
        manualRunService.startManualRun(FLOW_ID)
        advance(30 * MINUTE)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
        manualRunService.recordManualRunActivity(FLOW_ID)
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
    })

    it('starting again refreshes the expiry window', () => {
        manualRunService.startManualRun(FLOW_ID)
        advance(20 * MINUTE)
        manualRunService.startManualRun(FLOW_ID)
        advance(20 * MINUTE) // 40 min after first start, 20 min after restart
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(true)
    })

    it('clears all runs', () => {
        manualRunService.startManualRun(FLOW_ID)
        manualRunService.startManualRun('flow-2')
        manualRunService.clearAllManualRuns()
        expect(manualRunService.isManualRunActive(FLOW_ID)).toBe(false)
        expect(manualRunService.isManualRunActive('flow-2')).toBe(false)
    })
})
