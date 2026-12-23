import { useSelector } from 'react-redux'

export const useAuth = () => {
    const currentUser = useSelector((state) => state.auth.user)

    // The server runs in single-admin mode: an authenticated admin can access everything.
    const hasPermission = (permissionId) => {
        if (!currentUser) return false
        return true
    }

    const hasAssignedWorkspace = (workspaceId) => {
        return !!currentUser
    }

    const hasDisplay = (display) => {
        return !!currentUser
    }

    return { hasPermission, hasAssignedWorkspace, hasDisplay }
}
