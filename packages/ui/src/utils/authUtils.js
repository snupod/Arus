const getCurrentUser = () => {
    if (!localStorage.getItem('user') || localStorage.getItem('user') === 'undefined') return undefined
    return JSON.parse(localStorage.getItem('user'))
}

const updateCurrentUser = (user) => {
    let stringifiedUser = user
    if (typeof user === 'object') {
        stringifiedUser = JSON.stringify(user)
    }
    localStorage.setItem('user', stringifiedUser)
}

const removeCurrentUser = () => {
    localStorage.removeItem('isAuthenticated')
    localStorage.removeItem('isGlobal')
    localStorage.removeItem('user')
    localStorage.removeItem('permissions')
    localStorage.removeItem('features')
    localStorage.removeItem('isSSO')
}

const extractUser = (payload) => {
    const source = payload?.user ?? payload ?? {}
    return {
        id: source.id,
        email: source.email,
        name: source.name,
        isAdmin: source.isAdmin
    }
}

const updateStateAndLocalStorage = (state, payload) => {
    const user = extractUser(payload)
    state.user = user
    state.isAuthenticated = true
    state.isGlobal = !!user.isAdmin
    localStorage.setItem('isAuthenticated', 'true')
    localStorage.setItem('isGlobal', String(!!user.isAdmin))
    localStorage.setItem('user', JSON.stringify(user))
}

const AuthUtils = {
    getCurrentUser,
    updateCurrentUser,
    removeCurrentUser,
    updateStateAndLocalStorage,
    extractUser
}

export default AuthUtils
