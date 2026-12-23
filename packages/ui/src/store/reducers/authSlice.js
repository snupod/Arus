// authSlice.js
import { createSlice } from '@reduxjs/toolkit'
import AuthUtils from '@/utils/authUtils'

const initialState = {
    user: AuthUtils.getCurrentUser() || null,
    isAuthenticated: 'true' === localStorage.getItem('isAuthenticated'),
    isGlobal: 'true' === localStorage.getItem('isGlobal')
}

const authSlice = createSlice({
    name: 'auth',
    initialState,
    reducers: {
        loginSuccess: (state, action) => {
            AuthUtils.updateStateAndLocalStorage(state, action.payload)
        },
        logoutSuccess: (state) => {
            state.user = null
            state.isAuthenticated = false
            state.isGlobal = false
            AuthUtils.removeCurrentUser()
        }
    }
})

export const { loginSuccess, logoutSuccess } = authSlice.actions
export default authSlice.reducer
