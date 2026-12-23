/**
 * In-memory registry for n8n-style "manual run" mode.
 *
 * A manual run keeps a flow testable from the canvas even when it is not public.
 * Entries live in this server process only (enough for a single instance) and
 * expire after MANUAL_RUN_TTL_MS without activity.
 */

export const MANUAL_RUN_TTL_MS = 30 * 60 * 1000 // 30 minutes

export const MANUAL_RUN_REQUIRED_MESSAGE = 'Flow is not running. Start a manual run or publish the flow.'

/** chatflow id -> last activity timestamp (epoch ms) */
const activeManualRuns = new Map<string, number>()

const isExpired = (lastActivityAt: number, now: number): boolean => now - lastActivityAt >= MANUAL_RUN_TTL_MS

/** Drops expired entries so the map does not grow unbounded. Called on every start. */
const sweepExpired = (now: number): void => {
    for (const [chatflowId, lastActivityAt] of activeManualRuns) {
        if (isExpired(lastActivityAt, now)) activeManualRuns.delete(chatflowId)
    }
}

/** Marks a flow as manually running (or refreshes an existing manual run). */
const startManualRun = (chatflowId: string): void => {
    const now = Date.now()
    sweepExpired(now)
    activeManualRuns.set(chatflowId, now)
}

/** Stops a manual run. Returns true when one was active. */
const stopManualRun = (chatflowId: string): boolean => activeManualRuns.delete(chatflowId)

/** True while a non-expired manual run exists for the flow. Expired entries are removed lazily. */
const isManualRunActive = (chatflowId: string): boolean => {
    const lastActivityAt = activeManualRuns.get(chatflowId)
    if (lastActivityAt === undefined) return false
    if (isExpired(lastActivityAt, Date.now())) {
        activeManualRuns.delete(chatflowId)
        return false
    }
    return true
}

/** Refreshes the expiry timer of an active manual run; no-op when none is active. */
const recordManualRunActivity = (chatflowId: string): void => {
    if (isManualRunActive(chatflowId)) activeManualRuns.set(chatflowId, Date.now())
}

/** A flow may be executed when it is public or has an active manual run. */
const canRunChatflow = (chatflow: { id: string; isPublic?: boolean | null }): boolean =>
    chatflow.isPublic === true || isManualRunActive(chatflow.id)

/** Clears all manual runs. Used by tests and shutdown paths. */
const clearAllManualRuns = (): void => activeManualRuns.clear()

export default {
    startManualRun,
    stopManualRun,
    isManualRunActive,
    recordManualRunActivity,
    canRunChatflow,
    clearAllManualRuns
}
