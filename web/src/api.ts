export type User = { id: number; name: string; owner: boolean }
export type Channel = { id: number; name: string; voice: boolean }
export type State = { server: string; me: User; users: User[]; channels: Channel[]; setup?: boolean }
export type Message = {
  id: number
  body: string
  author: number
  created: number
  edited: boolean
  reactions: Record<string, number[]>
}
export type Status = { room: number; muted: boolean; camera: boolean; screen: boolean }
export type Presence = { online: Record<number, boolean>; voice: Record<number, Status> }
export async function api<T = unknown>(
  path: string,
  body?: unknown,
  method = body ? 'POST' : 'GET',
): Promise<T> {
  const res = await fetch('/api/' + path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!res.ok) {
    if (res.status === 401 && path !== 'login') location.reload()
    throw new Error((await res.text()).trim() || 'Не удалось выполнить запрос')
  }
  return res.json()
}
export function problem(e: unknown) {
  return e instanceof TypeError
    ? 'Проверьте соединение с сервером'
    : e instanceof Error
      ? e.message
      : 'Что-то пошло не так'
}
