export type Channel = 'phone' | 'email'
export type UsernameStatus = 'idle' | 'checking' | 'available' | 'taken' | 'invalid' | 'error'
export type Proof = { contact: string; code: string; challenge_id: string }
export const blankProof: Proof = { contact: '', code: '', challenge_id: '' }
const validPhone = (value: string) => /^1[3-9]\d{9}$/.test(value.replace(/^\+86/, ''))
const validEmail = (value: string) =>
  /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value) && value.length <= 254
export const validUsername = (value: string) => /^[A-Za-z][A-Za-z0-9_]{2,19}$/.test(value)
export const validPassword = (value: string) => {
  const bytes = new TextEncoder().encode(value).length
  return bytes >= 8 && bytes <= 72
}
export const validContact = (channel: Channel, value: string) =>
  channel === 'email' ? validEmail(value) : validPhone(value)
export const validProof = (channel: Channel, value: Proof) =>
  validContact(channel, value.contact) && /^\d{6}$/.test(value.code) && Boolean(value.challenge_id)
