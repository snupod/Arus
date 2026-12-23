import { useSelector } from 'react-redux'
import { useNavigate } from 'react-router-dom'

// material-ui
import { Divider, Box, List, ListItemButton, ListItemIcon, Typography } from '@mui/material'
import { useTheme } from '@mui/material/styles'

// project imports
import { useConfig } from '@/store/context/ConfigContext'

// API
import authApi from '@/api/auth'

// store
import { store } from '@/store'
import { logoutSuccess } from '@/store/reducers/authSlice'

// icons
import { IconFileText, IconLogout } from '@tabler/icons-react'

const CloudMenuList = () => {
    const customization = useSelector((state) => state.customization)
    const theme = useTheme()
    const navigate = useNavigate()

    const { isCloud } = useConfig()

    const signOutClicked = async () => {
        try {
            await authApi.logout()
        } catch (error) {
            console.error(error)
        }
        store.dispatch(logoutSuccess())
        navigate('/login', { replace: true })
    }

    return (
        <>
            {isCloud && (
                <Box>
                    <Divider sx={{ height: '1px', borderColor: theme.palette.grey[900] + 25, my: 0 }} />
                    <List sx={{ p: '16px', py: 2, display: 'flex', flexDirection: 'column', gap: 1 }}>
                        <a href='https://docs.arus.invalid' target='_blank' rel='noreferrer' style={{ textDecoration: 'none' }}>
                            <ListItemButton
                                sx={{
                                    borderRadius: `${customization.borderRadius}px`,
                                    alignItems: 'flex-start',
                                    backgroundColor: 'inherit',
                                    py: 1.25,
                                    pl: '24px'
                                }}
                            >
                                <ListItemIcon sx={{ my: 'auto', minWidth: 36 }}>
                                    <IconFileText size='1.3rem' strokeWidth='1.5' />
                                </ListItemIcon>
                                <Typography variant='body1' color='inherit' sx={{ my: 0.5 }}>
                                    Documentation
                                </Typography>
                            </ListItemButton>
                        </a>
                        <ListItemButton
                            onClick={signOutClicked}
                            sx={{
                                borderRadius: `${customization.borderRadius}px`,
                                alignItems: 'flex-start',
                                backgroundColor: 'inherit',
                                py: 1.25,
                                pl: '24px'
                            }}
                        >
                            <ListItemIcon sx={{ my: 'auto', minWidth: 36 }}>
                                <IconLogout size='1.3rem' strokeWidth='1.5' />
                            </ListItemIcon>
                            <Typography variant='body1' color='inherit' sx={{ my: 0.5 }}>
                                Logout
                            </Typography>
                        </ListItemButton>
                    </List>
                </Box>
            )}
        </>
    )
}

export default CloudMenuList
