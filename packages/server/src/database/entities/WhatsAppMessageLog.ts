/* eslint-disable */
import { Entity, Column, PrimaryGeneratedColumn, CreateDateColumn, Index } from 'typeorm'

export enum WhatsAppMessageDirection {
    INBOUND = 'inbound',
    OUTBOUND = 'outbound'
}

/**
 * Log of WhatsApp messages handled by Arus. Outbound rows double as the
 * source of truth for monthly quota counting per chatflow.
 */
@Entity('whatsapp_message_log')
export class WhatsAppMessageLog {
    @PrimaryGeneratedColumn('uuid')
    id: string

    /** Chatflow that produced or consumed this message */
    @Index()
    @Column({ type: 'varchar' })
    chatflowId: string

    /** WhatsApp contact number (E.164 digits) */
    @Index()
    @Column({ type: 'varchar' })
    contact: string

    @Column({ type: 'varchar', length: 16 })
    direction: string

    @Column({ nullable: true, type: 'text' })
    text?: string

    /** YYYY-MM bucket used for quota counting */
    @Index()
    @Column({ type: 'varchar', length: 7 })
    monthKey: string

    @Column({ type: 'timestamp' })
    @CreateDateColumn()
    createdDate: Date
}
