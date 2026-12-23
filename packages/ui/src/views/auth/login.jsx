import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'

// material-ui
import { Alert, Box, Stack, Typography, useTheme } from '@mui/material'
import { LoadingButton } from '@mui/lab'
import { IconExclamationCircle } from '@tabler/icons-react'

// project imports
import MainCard from '@/ui-component/cards/MainCard'
import { Input } from '@/ui-component/input/Input'

// API
import authApi from '@/api/auth'

// Hooks
import useApi from '@/hooks/useApi'
import { useError } from '@/store/context/ErrorContext'

// store
import { store } from '@/store'
import { loginSuccess } from '@/store/reducers/authSlice'

// ==============================|| LoginPage ||============================== //

const LoginPage = () => {
    const theme = useTheme()
    const navigate = useNavigate()
    const location = useLocation()
    const { authRateLimitError, setAuthRateLimitError } = useError()

    const emailInput = {
        label: 'Email',
        name: 'email',
        type: 'email',
        placeholder: 'admin@example.com'
    }
    const passwordInput = {
        label: 'Password',
        name: 'password',
        type: 'password',
        placeholder: '********',
        enablePasswordToggle: true
    }

    const [email, setEmail] = useState('')
    const [password, setPassword] = useState('')
    const [authError, setAuthError] = useState(undefined)

    const loginApi = useApi(authApi.login)

    const doLogin = (event) => {
        event.preventDefault()
        setAuthError(undefined)
        setAuthRateLimitError(null)
        loginApi.request({ email, password })
    }

    useEffect(() => {
        if (loginApi.error) {
            setAuthError(loginApi.error?.response?.data?.message || loginApi.error?.message || 'Login failed')
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [loginApi.error])

    useEffect(() => {
        if (loginApi.data) {
            store.dispatch(loginSuccess(loginApi.data))
            navigate(location.state?.path || '/', { replace: true })
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [loginApi.data])

    return (
        <MainCard maxWidth='sm'>
            <Stack flexDirection='column' sx={{ width: '480px', gap: 3 }}>
                {authRateLimitError && (
                    <Alert icon={<IconExclamationCircle />} variant='filled' severity='error'>
                        {authRateLimitError}
                    </Alert>
                )}
                {authError && (
                    <Alert icon={<IconExclamationCircle />} variant='filled' severity='error'>
                        {authError}
                    </Alert>
                )}
                <Typography variant='h1'>Sign In</Typography>
                <form onSubmit={doLogin}>
                    <Stack sx={{ width: '100%', flexDirection: 'column', alignItems: 'left', justifyContent: 'center', gap: 2 }}>
                        <Box sx={{ p: 0 }}>
                            <Typography>
                                Email<span style={{ color: 'red' }}>&nbsp;*</span>
                            </Typography>
                            <Input inputParam={emailInput} onChange={(newValue) => setEmail(newValue)} value={email} />
                        </Box>
                        <Box sx={{ p: 0 }}>
                            <Typography>
                                Password<span style={{ color: 'red' }}>&nbsp;*</span>
                            </Typography>
                            <Input inputParam={passwordInput} onChange={(newValue) => setPassword(newValue)} value={password} />
                        </Box>
                        <LoadingButton
                            loading={loginApi.loading}
                            disabled={!email || !password}
                            variant='contained'
                            style={{ borderRadius: 12, height: 40, marginRight: 5 }}
                            type='submit'
                        >
                            Login
                        </LoadingButton>
                    </Stack>
                </form>
                <Typography variant='body2' sx={{ color: theme.palette.grey[600], textAlign: 'center' }}>
                    Sign in with your admin account.
                </Typography>
            </Stack>
        </MainCard>
    )
}

export default LoginPage
