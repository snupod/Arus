import { useCallback, useContext, useEffect, useRef } from 'react'
import { UNSAFE_NavigationContext as NavigationContext } from 'react-router-dom'
import useConfirm from '@/hooks/useConfirm'

// https://stackoverflow.com/questions/71572678/react-router-v-6-useprompt-typescript

export function useBlocker(blocker, when = true) {
    const { navigator } = useContext(NavigationContext)

    useEffect(() => {
        if (!when) return

        const unblock = navigator.block((tx) => {
            const autoUnblockingTx = {
                ...tx,
                retry() {
                    unblock()
                    tx.retry()
                }
            }

            blocker(autoUnblockingTx)
        })

        return unblock
    }, [navigator, blocker, when])
}

export function usePrompt(message, when = true) {
    const { confirm } = useConfirm()
    // Keep the latest confirm without changing the blocker identity: a re-subscribed
    // blocker would re-block the retried navigation right after the user confirms.
    const confirmRef = useRef(confirm)
    confirmRef.current = confirm

    const blocker = useCallback(
        async (tx) => {
            const isConfirmed = await confirmRef.current({
                title: 'Unsaved changes',
                description: message,
                confirmButtonName: 'Leave',
                cancelButtonName: 'Stay'
            })
            if (isConfirmed) tx.retry()
        },
        [message]
    )

    useBlocker(blocker, when)
}
