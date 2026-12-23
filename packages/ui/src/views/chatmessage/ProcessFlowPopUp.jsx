import { useContext, useEffect, useRef, useState } from 'react'

// material-ui
import { useTheme } from '@mui/material/styles'
import { Box, ClickAwayListener, Paper, Popper, Typography } from '@mui/material'

// project imports
import MainCard from '@/ui-component/cards/MainCard'
import Transitions from '@/ui-component/extended/Transitions'
import { StyledFab } from '@/ui-component/button/StyledFab'
import AgentExecutedDataCard from './AgentExecutedDataCard'
import { flowContext } from '@/store/context/ReactFlowContext'

// icons
import { IconActivity, IconX } from '@tabler/icons-react'

// ==============================|| PROCESS FLOW POPUP ||============================== //

const ProcessFlowPopUp = ({ hidden = false, chatflowid }) => {
    const theme = useTheme()
    const { agentflowExecutedData } = useContext(flowContext)

    const [open, setOpen] = useState(false)
    const anchorRef = useRef(null)
    const prevOpen = useRef(open)

    const handleToggle = () => {
        setOpen((prevOpen) => !prevOpen)
    }

    const handleClose = (event) => {
        if (anchorRef.current && anchorRef.current.contains(event.target)) {
            return
        }
        setOpen(false)
    }

    useEffect(() => {
        if (prevOpen.current === true && open === false) {
            anchorRef.current.focus()
        }
        prevOpen.current = open
    }, [open])

    return (
        <>
            {!hidden && (
                <StyledFab
                    sx={{ position: 'absolute', right: 140, top: 20 }}
                    ref={anchorRef}
                    size='small'
                    color='primary'
                    aria-label='process'
                    title='Process Flow'
                    onClick={handleToggle}
                >
                    {open ? <IconX /> : <IconActivity />}
                </StyledFab>
            )}

            <Popper
                placement='bottom-end'
                open={open && !hidden}
                anchorEl={anchorRef.current}
                role={undefined}
                transition
                disablePortal
                popperOptions={{
                    modifiers: [
                        {
                            name: 'offset',
                            options: {
                                offset: [140, 14]
                            }
                        }
                    ]
                }}
                sx={{ zIndex: 1000 }}
            >
                {({ TransitionProps }) => (
                    <Transitions in={open} {...TransitionProps}>
                        <Paper>
                            <ClickAwayListener onClickAway={handleClose}>
                                <MainCard
                                    elevation={16}
                                    border={false}
                                    content={false}
                                    sx={{
                                        p: 2,
                                        width: '400px',
                                        maxWidth: '100%'
                                    }}
                                    boxShadow
                                    shadow={theme.shadows[16]}
                                >
                                    <Typography variant='h4' sx={{ mt: 1, mb: 2 }}>
                                        Process Flow
                                    </Typography>
                                    <Box
                                        sx={{
                                            maxHeight: '60vh',
                                            overflowY: 'auto',
                                            pr: 1,
                                            mr: -1
                                        }}
                                    >
                                        {Array.isArray(agentflowExecutedData) && agentflowExecutedData.length ? (
                                            agentflowExecutedData.map((run, index) => (
                                                <Box key={run.id || index} sx={{ mb: 2 }}>
                                                    <Typography variant='body2' sx={{ mb: 0.5, opacity: 0.7 }}>
                                                        {run.createdAt ? new Date(run.createdAt).toLocaleString() : '-'}
                                                        {run.status ? ` · ${run.status}` : ''}
                                                    </Typography>
                                                    <AgentExecutedDataCard
                                                        status={run.status}
                                                        execution={run.execution}
                                                        agentflowId={chatflowid}
                                                        sessionId={''}
                                                    />
                                                </Box>
                                            ))
                                        ) : (
                                            <Typography sx={{ mb: 2, opacity: 0.7 }}>
                                                No execution yet. Run the flow from the chat to see its process here.
                                            </Typography>
                                        )}
                                    </Box>
                                </MainCard>
                            </ClickAwayListener>
                        </Paper>
                    </Transitions>
                )}
            </Popper>
        </>
    )
}

export default ProcessFlowPopUp
