/**
 * Single-tenant defaults for the Arus open-source core.
 *
 * The multi-tenant enterprise layer has been removed. All data belongs to
 * one implicit workspace and organization, so anywhere the old code needed
 * an organization id for storage paths or usage metering we pass these
 * constants instead.
 */
export const DEFAULT_WORKSPACE_ID = 'default'
export const DEFAULT_WORKSPACE_NAME = 'Default'
export const DEFAULT_ORGANIZATION_ID = ''
export const DEFAULT_SUBSCRIPTION_ID = ''
