import { NextFunction, Request, Response } from 'express'
import { Platform } from '../Interface'

/**
 * Clean-room identity manager for the Arus open-source core.
 *
 * Arus self-hosted runs as a single-admin, single-workspace deployment:
 * there are no subscription plans, SSO providers or license checks.
 * The class name and a few method names are kept so existing call sites
 * (queue, schedules, services) keep working without changes.
 */
export class IdentityManager {
    private static instance: IdentityManager

    public static async getInstance(): Promise<IdentityManager> {
        if (!IdentityManager.instance) {
            IdentityManager.instance = new IdentityManager()
        }
        return IdentityManager.instance
    }

    public getPlatformType(): Platform {
        return Platform.OPEN_SOURCE
    }

    public isCloud(): boolean {
        return false
    }

    public isLicenseValid(): boolean {
        return true
    }

    public async getFeaturesByPlan(_subscriptionId?: string): Promise<Record<string, string>> {
        return {}
    }

    public async getProductIdFromSubscription(_subscriptionId?: string): Promise<string> {
        return ''
    }

    /**
     * All features are part of the open-source core, so the check is a
     * passthrough middleware. Kept as static (matching route call sites)
     * and as an instance method for service code.
     */
    public static checkFeatureByPlan(_feature: string) {
        return (_req: Request, _res: Response, next: NextFunction) => next()
    }

    public checkFeatureByPlan(_feature: string) {
        return IdentityManager.checkFeatureByPlan(_feature)
    }

    public async initializeSSO(_app: unknown): Promise<void> {
        // SSO is not part of the Arus open-source core.
    }
}
