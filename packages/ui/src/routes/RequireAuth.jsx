import PropTypes from 'prop-types'
import { useSelector } from 'react-redux'
import { Navigate } from 'react-router'
import { useLocation } from 'react-router-dom'

export const RequireAuth = ({ children }) => {
    const location = useLocation()
    const currentUser = useSelector((state) => state.auth.user)

    if (!currentUser) {
        return <Navigate to='/login' replace state={{ path: location.pathname }} />
    }

    return children
}

RequireAuth.propTypes = {
    children: PropTypes.element
}
