import { createPortal } from 'react-dom'
import { useDispatch } from 'react-redux'
import { useEffect, useState } from 'react'
import PropTypes from 'prop-types'

// material-ui
import {
    Box,
    Button,
    Dialog,
    DialogActions,
    DialogContent,
    DialogTitle,
    IconButton,
    MenuItem,
    Select,
    Stack,
    TextField,
    Typography
} from '@mui/material'

// store
import { enqueueSnackbar as enqueueSnackbarAction } from '@/store/actions'
import useNotifier from '@/utils/useNotifier'
import useConfirm from '@/hooks/useConfirm'

// project imports
import { StyledButton } from '@/ui-component/button/StyledButton'
import { CodeEditor } from '@/ui-component/editor/CodeEditor'
import customNodesApi from '@/api/customnodes'

// icons
import { IconPlus, IconTrash } from '@tabler/icons-react'

const INPUT_TYPES = ['string', 'number', 'boolean', 'password', 'json']

const DEFAULT_CODE = `// Input tersedia sebagai variabel dengan prefix $, contoh: $nama
// Kembalikan string atau object
return \`Hello from \${$nama}\`
`

const emptyInput = () => ({ label: '', name: '', type: 'string', default: '' })

const CustomNodeDialog = ({ show, dialogProps, onCancel, onSaved }) => {
    const portalElement = document.getElementById('portal')
    const dispatch = useDispatch()
    const { confirm } = useConfirm()

    const [name, setName] = useState('')
    const [description, setDescription] = useState('')
    const [inputs, setInputs] = useState([])
    const [code, setCode] = useState(DEFAULT_CODE)
    const [saving, setSaving] = useState(false)

    const enqueueSnackbar = (...args) => dispatch(enqueueSnackbarAction(...args))
    useNotifier()

    const isEdit = dialogProps?.type === 'EDIT' && dialogProps?.data?.id

    useEffect(() => {
        if (!show) return
        if (dialogProps?.type === 'EDIT' && dialogProps.data) {
            setName(dialogProps.data.name || '')
            setDescription(dialogProps.data.description || '')
            try {
                const parsed = JSON.parse(dialogProps.data.inputs || '[]')
                setInputs(Array.isArray(parsed) ? parsed : [])
            } catch {
                setInputs([])
            }
            setCode(dialogProps.data.code || DEFAULT_CODE)
        } else {
            setName('')
            setDescription('')
            setInputs([])
            setCode(DEFAULT_CODE)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [show, dialogProps])

    const updateInput = (index, key, value) => {
        setInputs((prev) => prev.map((inp, i) => (i === index ? { ...inp, [key]: value } : inp)))
    }

    const handleSave = async () => {
        if (!name.trim()) {
            enqueueSnackbar({
                message: 'Nama node wajib diisi',
                options: { key: new Date().getTime() + Math.random(), variant: 'error' }
            })
            return
        }
        setSaving(true)
        const body = { name: name.trim(), description, inputs, code }
        try {
            if (isEdit) {
                await customNodesApi.updateCustomNode(dialogProps.data.id, body)
            } else {
                await customNodesApi.createCustomNode(body)
            }
            enqueueSnackbar({
                message: 'Custom node disimpan',
                options: { key: new Date().getTime() + Math.random(), variant: 'success' }
            })
            if (onSaved) onSaved()
            if (onCancel) onCancel()
        } catch (error) {
            enqueueSnackbar({
                message: error?.response?.data?.message || error?.message || 'Gagal menyimpan custom node',
                options: { key: new Date().getTime() + Math.random(), variant: 'error', persist: true }
            })
        } finally {
            setSaving(false)
        }
    }

    const handleDelete = async () => {
        if (!isEdit) return
        const isConfirmed = await confirm({
            title: 'Hapus Custom Node',
            description: `Hapus "${dialogProps.data.name}"?`,
            confirmButtonName: 'Hapus',
            cancelButtonName: 'Batal'
        })
        if (!isConfirmed) return
        try {
            await customNodesApi.deleteCustomNode(dialogProps.data.id)
            if (onSaved) onSaved()
            if (onCancel) onCancel()
        } catch (error) {
            enqueueSnackbar({
                message: error?.response?.data?.message || error?.message || 'Gagal menghapus custom node',
                options: { key: new Date().getTime() + Math.random(), variant: 'error', persist: true }
            })
        }
    }

    const component = show ? (
        <Dialog fullWidth maxWidth='md' open={show} onClose={onCancel} aria-labelledby='custom-node-dialog-title'>
            <DialogTitle id='custom-node-dialog-title' sx={{ fontSize: '1rem' }}>
                {isEdit ? 'Edit Custom Node' : 'Create Custom Node'}
            </DialogTitle>
            <DialogContent>
                <Stack sx={{ gap: 2, mt: 1 }}>
                    <TextField label='Name' value={name} onChange={(e) => setName(e.target.value)} fullWidth />
                    <TextField
                        label='Description'
                        value={description}
                        onChange={(e) => setDescription(e.target.value)}
                        fullWidth
                        multiline
                        minRows={2}
                    />

                    <Box>
                        <Stack direction='row' alignItems='center' justifyContent='space-between'>
                            <Typography variant='h5'>Inputs</Typography>
                            <Button size='small' startIcon={<IconPlus size={16} />} onClick={() => setInputs((prev) => [...prev, emptyInput()])}>
                                Add Input
                            </Button>
                        </Stack>
                        {inputs.length === 0 && (
                            <Typography sx={{ opacity: 0.7, fontSize: '0.85rem', mt: 1 }}>
                                Belum ada input. Input bisa diakses di kode dengan prefix $, misalnya $nama.
                            </Typography>
                        )}
                        {inputs.map((inp, index) => (
                            <Stack key={index} direction={{ xs: 'column', sm: 'row' }} sx={{ gap: 1, mt: 1 }} alignItems='center'>
                                <TextField
                                    label='Label'
                                    size='small'
                                    value={inp.label || ''}
                                    onChange={(e) => updateInput(index, 'label', e.target.value)}
                                />
                                <TextField
                                    label='Name (variabel)'
                                    size='small'
                                    value={inp.name || ''}
                                    onChange={(e) => updateInput(index, 'name', e.target.value)}
                                />
                                <Select
                                    size='small'
                                    value={inp.type || 'string'}
                                    onChange={(e) => updateInput(index, 'type', e.target.value)}
                                    sx={{ minWidth: 120 }}
                                >
                                    {INPUT_TYPES.map((t) => (
                                        <MenuItem key={t} value={t}>
                                            {t}
                                        </MenuItem>
                                    ))}
                                </Select>
                                <TextField
                                    label='Default'
                                    size='small'
                                    value={inp.default ?? ''}
                                    onChange={(e) => updateInput(index, 'default', e.target.value)}
                                />
                                <IconButton
                                    size='small'
                                    onClick={() => setInputs((prev) => prev.filter((_, i) => i !== index))}
                                    aria-label='delete input'
                                >
                                    <IconTrash size={16} />
                                </IconButton>
                            </Stack>
                        ))}
                    </Box>

                    <Box>
                        <Typography variant='h5' sx={{ mb: 1 }}>
                            Javascript Function
                        </Typography>
                        <CodeEditor value={code} lang='js' height='260px' onValueChange={(value) => setCode(value)} />
                    </Box>
                </Stack>
            </DialogContent>
            <DialogActions>
                {isEdit && (
                    <Button color='error' onClick={handleDelete} sx={{ mr: 'auto' }}>
                        Delete
                    </Button>
                )}
                <Button onClick={onCancel}>Cancel</Button>
                <StyledButton variant='contained' disabled={saving} onClick={handleSave}>
                    {saving ? 'Saving...' : 'Save'}
                </StyledButton>
            </DialogActions>
        </Dialog>
    ) : null

    return createPortal(component, portalElement)
}

CustomNodeDialog.propTypes = {
    show: PropTypes.bool,
    dialogProps: PropTypes.object,
    onCancel: PropTypes.func,
    onSaved: PropTypes.func
}

export default CustomNodeDialog
