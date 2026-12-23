import { useSelector } from 'react-redux'
import { Navigate } from 'react-router-dom'

// Import default view component
import Chatflows from '@/views/chatflows'

/**
 * Component that redirects to the default page when authenticated.
 * Unauthenticated users are sent to the login page.
 */
export const DefaultRedirect = () => {
    const currentUser = useSelector((state) => state.auth.user)

    if (!currentUser) {
        return <Navigate to='/login' replace />
    }

    return <Chatflows />
}
