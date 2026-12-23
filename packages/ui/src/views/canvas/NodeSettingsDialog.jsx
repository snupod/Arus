import { useState } from 'react'
import { createPortal } from 'react-dom'
import PropTypes from 'prop-types'

// material-ui
import { Box, Button, Dialog, DialogContent, DialogTitle, Typography } from '@mui/material'

// project imports
import NodeInputHandler from './NodeInputHandler'
import AdditionalParamsDialog from '@/ui-component/dialog/AdditionalParamsDialog'

// ===========================|| NODE SETTINGS DIALOG ||=========================== //

const NodeSettingsDialog = ({ show, dialogProps, onCancel }) => {
    const portalElement = document.getElementById('portal')
    const data = dialogProps?.data
    const [showAdditionalParams, setShowAdditionalParams] = useState(false)

    if (!data) return null

    const visibleParams = (data.inputParams || []).filter((p) => !p.hidden && p.display !== false && !p.additionalParams)
    const additionalParams = (data.inputParams || []).filter((p) => !p.hidden && p.additionalParams)

    const component = show ? (
        <Dialog fullWidth maxWidth='md' open={show} onClose={onCancel} aria-labelledby='node-settings-title'>
            <DialogTitle sx={{ fontSize: '1rem' }} id='node-settings-title'>
                {data.label}
            </DialogTitle>
            <DialogContent>
                {visibleParams.length === 0 && (
                    <Typography sx={{ opacity: 0.7, mb: 2 }}>This node has no editable parameters.</Typography>
                )}
                {visibleParams.map((inputParam, index) => (
                    <NodeInputHandler key={index} inputParam={inputParam} data={data} onHideNodeInfoDialog={() => {}} />
                ))}
                {additionalParams.length > 0 && (
                    <Box sx={{ textAlign: 'center', mt: 2 }}>
                        <Button sx={{ borderRadius: 25, width: '90%' }} variant='outlined' onClick={() => setShowAdditionalParams(true)}>
                            Additional Parameters
                        </Button>
                    </Box>
                )}
            </DialogContent>
            <AdditionalParamsDialog
                show={showAdditionalParams}
                dialogProps={{
                    data,
                    inputParams: additionalParams,
                    confirmButtonName: 'Save',
                    cancelButtonName: 'Cancel'
                }}
                onCancel={() => setShowAdditionalParams(false)}
            />
        </Dialog>
    ) : null

    return createPortal(component, portalElement)
}

NodeSettingsDialog.propTypes = {
    show: PropTypes.bool,
    dialogProps: PropTypes.object,
    onCancel: PropTypes.func
}

export default NodeSettingsDialog
