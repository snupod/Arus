import client from './client'

// auth
const login = (body) => client.post(`/auth/login`, body)
const logout = () => client.post(`/auth/logout`)
const getMe = () => client.get(`/auth/me`)

export default {
    login,
    logout,
    getMe
}
