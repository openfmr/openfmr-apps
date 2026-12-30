import { createContext } from 'react'

/** What people do in a clinic. The words are the texts `role.…`. A role never gives or takes a right: the engine does. */
export const roles = ['staff', 'nurse', 'doctor', 'administrator'] as const
export type Role = (typeof roles)[number]

/** The role of the person who is logged in. */
export const MyRole = createContext<Role>('staff')

/** Somebody whose role is not known, or not one of these, is treated like the staff at the desk. */
export const roleOf = (name?: string): Role => roles.find((r) => r === name) ?? 'staff'
