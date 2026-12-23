import { useEffect, useState } from 'react'

// material-ui
import { Button, Chip, IconButton, Paper, Stack, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography } from '@mui/material'

// project imports
import MainCard from '@/ui-component/cards/MainCard'
import ViewHeader from '@/layout/MainLayout/ViewHeader'
import ErrorBoundary from '@/ErrorBoundary'
import CustomNodeDialog from '@/ui-component/dialog/CustomNodeDialog'

// API
import customNodesApi from '@/api/customnodes'

// Hooks
import useApi from '@/hooks/useApi'

// const
import { useError } from '@/store/context/ErrorContext'

// icons
import { IconCode, IconEdit, IconPlus } from '@tabler/icons-react'

const parseInputCount = (inputs) => {
    try {
        const parsed = JSON.parse(inputs || '[]')
        return Array.isArray(parsed) ? parsed.length : 0
    } catch {
        return 0
    }
}

// ==============================|| CUSTOM NODES ||============================== //

const CustomNodes = () => {
    const getAllCustomNodesApi = useApi(customNodesApi.getAllCustomNodes)
    const { error, setError } = useError()

    const [search, setSearch] = useState('')
    const [dialogOpen, setDialogOpen] = useState(false)
    const [dialogData, setDialogData] = useState({ type: 'ADD', data: null })

    const refresh = () => getAllCustomNodesApi.request()

    useEffect(() => {
        refresh()
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [])

    useEffect(() => {
        if (getAllCustomNodesApi.error) setError(getAllCustomNodesApi.error)
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [getAllCustomNodesApi.error])

    const openDialog = (type, data = null) => {
        setDialogData({ type, data })
        setDialogOpen(true)
    }

    const rows = (getAllCustomNodesApi.data || []).filter((node) => node.name.toLowerCase().includes(search.toLowerCase()))

    return (
        <MainCard>
            {error ? (
                <ErrorBoundary error={error} />
            ) : (
                <Stack sx={{ gap: 3 }}>
                    <ViewHeader
                        onSearchChange={(e) => setSearch(e.target.value)}
                        search
                        searchPlaceholder='Search Custom Node'
                        title='Custom Nodes'
                        description='Build your own nodes - available in Chatflows and Agentflows'
                    >
                        <Button variant='contained' onClick={() => openDialog('ADD')} startIcon={<IconPlus />} sx={{ borderRadius: 2, height: 40 }}>
                            Add New
                        </Button>
                    </ViewHeader>

                    {rows.length === 0 ? (
                        <Stack sx={{ alignItems: 'center', justifyContent: 'center', py: 6, gap: 1 }}>
                            <IconCode size={48} />
                            <Typography>No Custom Nodes Yet</Typography>
                        </Stack>
                    ) : (
                        <TableContainer component={Paper} sx={{ background: 'transparent' }}>
                            <Table>
                                <TableHead>
                                    <TableRow>
                                        <TableCell>Name</TableCell>
                                        <TableCell>Description</TableCell>
                                        <TableCell>Inputs</TableCell>
                                        <TableCell align='right'>Actions</TableCell>
                                    </TableRow>
                                </TableHead>
                                <TableBody>
                                    {rows.map((node) => (
                                        <TableRow key={node.id} hover>
                                            <TableCell>{node.name}</TableCell>
                                            <TableCell>{node.description || '-'}</TableCell>
                                            <TableCell>
                                                <Chip size='small' label={`${parseInputCount(node.inputs)} input`} />
                                            </TableCell>
                                            <TableCell align='right'>
                                                <IconButton size='small' onClick={() => openDialog('EDIT', node)} aria-label='edit'>
                                                    <IconEdit size={16} />
                                                </IconButton>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </TableContainer>
                    )}
                </Stack>
            )}

            <CustomNodeDialog
                show={dialogOpen}
                dialogProps={dialogData}
                onCancel={() => setDialogOpen(false)}
                onSaved={refresh}
            />
        </MainCard>
    )
}

export default CustomNodes
