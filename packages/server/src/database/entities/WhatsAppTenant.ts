/* eslint-disable */
import { Entity, Column, PrimaryGeneratedColumn, CreateDateColumn, UpdateDateColumn, Index } from 'typeorm'

/**
 * A tenant of the WhatsApp channel: maps a WhatsApp business number
 * (Cloud API `phone_number_id`) to the chatflow that answers for it,
 * with an optional per-tenant monthly quota.
 */
@Entity('whatsapp_tenant')
export class WhatsAppTenant {
    @PrimaryGeneratedColumn('uuid')
    id: string

    @Column({ type: 'varchar' })
    name: string

    /** WhatsApp Cloud API phone number id (value.metadata.phone_number_id) */
    @Index({ unique: true })
    @Column({ type: 'varchar' })
    phoneNumberId: string

    /** Chatflow that answers messages for this tenant */
    @Index()
    @Column({ type: 'varchar' })
    chatflowId: string

    /** Monthly reply quota; 0 falls back to ARUS_WHATSAPP_MONTHLY_QUOTA */
    @Column({ type: 'integer', default: 0 })
    monthlyQuota: number

    @Column({ type: 'boolean', default: true })
    enabled: boolean

    @Column({ type: 'timestamp' })
    @CreateDateColumn()
    createdDate: Date

    @Column({ type: 'timestamp' })
    @UpdateDateColumn()
    updatedDate: Date
}
