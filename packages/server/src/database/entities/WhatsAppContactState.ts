/* eslint-disable */
import { Entity, Column, PrimaryGeneratedColumn, CreateDateColumn, UpdateDateColumn, Index } from 'typeorm'

export enum WhatsAppContactMode {
    BOT = 'bot',
    HUMAN = 'human'
}

/**
 * Per-contact conversation mode. When a contact is switched to `human`
 * (handover), Arus stops replying automatically until it is switched back.
 */
@Entity('whatsapp_contact_state')
export class WhatsAppContactState {
    @PrimaryGeneratedColumn('uuid')
    id: string

    @Index()
    @Column({ type: 'varchar' })
    chatflowId: string

    @Index()
    @Column({ type: 'varchar' })
    contact: string

    @Column({ type: 'varchar', length: 16, default: 'bot' })
    mode: string

    @Column({ type: 'timestamp' })
    @CreateDateColumn()
    createdDate: Date

    @Column({ type: 'timestamp' })
    @UpdateDateColumn()
    updatedDate: Date
}
