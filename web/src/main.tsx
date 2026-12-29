import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import {
  ArrowRight,
  AtSign,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  Crown,
  Eye,
  EyeOff,
  Hash,
  Headphones,
  HeadphoneOff,
  LockKeyhole,
  LogOut,
  Menu,
  MessageCircle,
  Mic,
  MicOff,
  Orbit,
  PhoneOff,
  Plus,
  Server,
  Settings,
  UserRound,
  UserRoundPlus,
  Users,
  Volume2,
  X,
} from 'lucide-react'
import '@fontsource-variable/manrope/index.css'
import { api, problem, type State, type User, type Presence, type Channel } from './api'
import { Call, type Packet } from './call'
import { Chat, Stage, Audio } from './room'
import './style.css'

export function Avatar({ user, online, size = 36 }: { user: User; online?: boolean; size?: number }) {
  return (
    <span
      aria-hidden
      className="avatar"
      style={{
        width: size,
        height: size,
        fontSize: size * 0.44,
        background: ['#7964de', '#b35876', '#267e7a', '#9466ab', '#4a78b8', '#ac663b'][user.id % 6],
      }}
    >
      {user.name[0]?.toUpperCase()}
      {online !== undefined && <i className={online ? 'online' : ''} />}
    </span>
  )
}
export function Icon({
  title,
  children,
  onClick,
  active = false,
  danger = false,
}: {
  title: string
  children: ReactNode
  onClick: () => void
  active?: boolean
  danger?: boolean
}) {
  return (
    <button
      aria-label={title}
      title={title}
      className={'icon ' + (active ? 'active ' : '') + (danger ? 'danger' : '')}
      onClick={onClick}
    >
      {children}
    </button>
  )
}
function Login({ setup, reload }: { setup: boolean; reload: () => Promise<void> }) {
  const [initialInvite] = useState(() => new URLSearchParams(location.hash.slice(1)).get('invite') || '')
  const [invite, setInvite] = useState(initialInvite)
  useEffect(() => {
    if (initialInvite) history.replaceState(null, '', '/')
  }, [initialInvite])
  const register = setup || !!invite
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [show, setShow] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true)
    setError('')
    const form = Object.fromEntries(new FormData(e.currentTarget))
    try {
      await api(register ? 'register' : 'login', { ...form, invite: invite.trim().split('#invite=').pop() })
      history.replaceState(null, '', '/')
      await reload()
    } catch (e) {
      setError(problem(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="login">
      <div className="scene">
        <div className="brand">
          <img src="/orbit.svg" alt="" />
          Орбита
        </div>
        <div className="caption">
          <div className="overline">
            <span />
            ПРОСТРАНСТВО ДЛЯ СВОИХ
          </div>
          <h1>
            Всегда на связи<span>.</span>
          </h1>
        </div>
      </div>
      <div className="access">
        <form onSubmit={submit}>
          <div className="accountMark">{setup ? <Server /> : register ? <UserRoundPlus /> : <Orbit />}</div>
          <h2>{setup ? 'Создайте сервер' : register ? 'Вас пригласили' : 'С возвращением!'}</h2>
          <p>
            {setup
              ? 'Выберите имя сервера и создайте свой аккаунт.'
              : register
                ? 'Придумайте имя и пароль для входа в Орбиту.'
                : 'Войдите, чтобы продолжить общение.'}
          </p>
          {setup && !initialInvite && (
            <label>
              Ссылка владельца
              <input
                required
                value={invite}
                onChange={(e) => setInvite(e.target.value)}
                placeholder="Вставьте ссылку или код"
              />
              <small>
                Получите ссылку на сервере<code>docker compose exec app cat /data/owner-link</code>
              </small>
            </label>
          )}
          {setup && (
            <label>
              Название сервера
              <div className="field">
                <Server />
                <input name="server" required placeholder="Например, Космодром" maxLength={36} />
              </div>
            </label>
          )}
          <label>
            Имя пользователя
            <div className="field">
              <UserRound />
              <input name="name" required maxLength={24} placeholder="Ваше имя" autoComplete="username" />
            </div>
          </label>
          <label>
            Пароль
            <div className="field">
              <LockKeyhole />
              <input
                name="password"
                type={show ? 'text' : 'password'}
                required
                minLength={8}
                placeholder={register ? 'Минимум 8 символов' : 'Введите пароль'}
                autoComplete={register ? 'new-password' : 'current-password'}
              />
              <button
                type="button"
                className="icon"
                aria-label="Показать пароль"
                onClick={() => setShow(!show)}
              >
                {show ? <EyeOff /> : <Eye />}
              </button>
            </div>
          </label>
          {error && <p role="alert">{error}</p>}
          <button className="primary wide" disabled={busy}>
            {busy ? 'Подождите…' : setup ? 'Создать сервер' : register ? 'Присоединиться' : 'Войти'}
            <ArrowRight />
          </button>
          {!setup &&
            (register ? (
              <button
                type="button"
                className="textBtn"
                onClick={() => {
                  history.replaceState(null, '', '/')
                  setInvite('')
                  setError('')
                }}
              >
                Уже есть аккаунт? Войти
              </button>
            ) : (
              <small className="inviteHint">
                <LockKeyhole />
                Регистрация только по приглашению
              </small>
            ))}
        </form>
      </div>
    </div>
  )
}

type Modal = 'invite' | 'voice' | 'text' | 'settings' | ''
function Dialog({ close, title, children }: { close: () => void; title: string; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    ref.current?.showModal()
  }, [])
  return (
    <dialog
      ref={ref}
      onCancel={close}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <section>
        <header>
          <h2>{title}</h2>
          <Icon title="Закрыть" onClick={close}>
            <X />
          </Icon>
        </header>
        {children}
      </section>
    </dialog>
  )
}

const empty: Presence = { online: {}, voice: {} }
function Workspace({ state, reload }: { state: State; reload: () => Promise<void> }) {
  const { me, channels, server, users } = state
  const [target, setTarget] = useState(1),
    [dm, setDm] = useState(false)
  const [presence, setPresence] = useState(empty),
    [connected, setConnected] = useState(false)
  const [view, setView] = useState(''),
    [members, setMembers] = useState(innerWidth >= 1100)
  const [modal, setModal] = useState<Modal>(''),
    [link, setLink] = useState(''),
    [copied, setCopied] = useState(false)
  const [unread, setUnread] = useState<Set<number>>(new Set())
  const [revisions, revise] = useState<Record<number, number>>({})
  const [fold, collapse] = useState([false, false])
  const [toast, setToast] = useState(''),
    timer = useRef(0)
  const socket = useRef<WebSocket | null>(null),
    current = useRef(target)
  const [, render] = useState(0)
  function notice(s: string) {
    setToast(s)
    clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setToast(''), 5000)
  }
  const [call] = useState(
    () =>
      new Call(
        me.id,
        (v) => {
          const ws = socket.current
          if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(v))
        },
        () => render((i) => i + 1),
        notice,
      ),
  )
  useEffect(() => {
    let stopped = false,
      retry = 0
    function connect() {
      const ws = new WebSocket(
        (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/ws',
      )
      socket.current = ws
      ws.onopen = () => {
        setConnected(true)
        reload().catch(() => {})
        revise({ 0: Date.now() })
      }
      ws.onmessage = (e) => {
        const p: Packet = JSON.parse(e.data)
        if (p.type === 'refresh') reload().catch((e) => notice(problem(e)))
        if (p.type === 'presence') setPresence(p)
        if (p.type === 'change') {
          revise((prev) => ({ ...prev, [p.target]: (prev[p.target] || 0) + 1 }))
          if (p.fresh && p.target !== current.current) setUnread((prev) => new Set([...prev, p.target]))
        }
        call.onPacket(p)
      }
      ws.onclose = () => {
        if (stopped) return
        setConnected(false)
        setPresence(empty)
        call.leave(false)
        retry = window.setTimeout(async () => {
          try {
            await reload()
          } catch {}
          if (!stopped) connect()
        }, 1800)
      }
    }
    connect()
    return () => {
      stopped = true
      clearTimeout(retry)
      call.leave()
      socket.current?.close()
    }
  }, [])
  const selected = channels.find((c) => c.id === target),
    peer = users.find((u) => u.id === -target)
  const voice = channels.find((c) => c.id === call.room)
  function select(id: number) {
    setDm(id <= 0)
    setTarget(id)
    current.current = id
    setView('')
    setUnread((s) => {
      const n = new Set(s)
      n.delete(id)
      return n
    })
  }
  function member(u: User) {
    return (
      <button
        className={'row person ' + (target === -u.id ? 'selected' : '')}
        key={u.id}
        onClick={() => (u.id === me.id ? setModal('settings') : select(-u.id))}
      >
        <Avatar user={u} online={!!presence.online[u.id]} size={32} />
        <span>{u.name}</span>
        {u.owner && <Crown className="crown" />}
        {unread.has(-u.id) && <b className="dot" />}
      </button>
    )
  }
  async function invite() {
    setModal('invite')
    setLink('')
    setCopied(false)
    try {
      const r = await api<{ invite: string }>('invite', {})
      setLink(location.origin + '/#invite=' + r.invite)
    } catch (e) {
      setModal('')
      notice(problem(e))
    }
  }
  async function create(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const name = new FormData(e.currentTarget).get('name')
    try {
      const c = await api<Channel>('channels', { name, voice: modal === 'voice' })
      await reload()
      setModal('')
      collapse([false, false])
      if (!c.voice) select(c.id)
    } catch (e) {
      notice(problem(e))
    }
  }
  const count = Object.keys(presence.online).length
  const roomUsers = (id: number) => users.filter((u) => presence.voice[u.id]?.room === id)
  function category(isVoice: boolean) {
    const idx = +isVoice
    return (
      <div className="category">
        <div className="label">
          <button onClick={() => collapse(fold.map((v, i) => (i === idx ? !v : v)))}>
            {fold[idx] ? <ChevronRight /> : <ChevronDown />}
            {isVoice ? 'Голосовые каналы' : 'Текстовые каналы'}
          </button>
          {me.owner && (
            <Icon
              title={isVoice ? 'Создать голосовой канал' : 'Создать текстовый канал'}
              onClick={() => setModal(isVoice ? 'voice' : 'text')}
            >
              <Plus />
            </Icon>
          )}
        </div>
        {!fold[idx] &&
          channels
            .filter((c) => c.voice === isVoice)
            .map((c) => (
              <div key={c.id}>
                <button
                  className={
                    'row channel ' +
                    (target === c.id || call.room === c.id ? 'selected ' : '') +
                    (unread.has(c.id) ? 'unread' : '')
                  }
                  onClick={() => {
                    if (!isVoice) return select(c.id)
                    if (!connected) return notice('Дождитесь подключения к серверу')
                    if (call.room !== c.id) call.join(c.id)
                    setView('')
                  }}
                >
                  {isVoice ? <Volume2 /> : <Hash />}
                  <span>{c.name}</span>
                  {unread.has(c.id) && <b className="dot" />}
                  {isVoice && roomUsers(c.id).length > 0 && <small>{roomUsers(c.id).length}/6</small>}
                </button>
                {isVoice &&
                  roomUsers(c.id).map((u) => (
                    <button
                      key={u.id}
                      className="row caller"
                      onClick={() => u.id !== me.id && select(-u.id)}
                    >
                      <Avatar user={u} size={22} />
                      <span>{u.name}</span>
                      {presence.voice[u.id].muted && <MicOff />}
                    </button>
                  ))}
              </div>
            ))}
      </div>
    )
  }
  return (
    <div className={'app ' + view}>
      {view && <button className="scrim" aria-label="Закрыть панель" onClick={() => setView('')} />}
      <nav>
        <button
          title="Личные сообщения"
          className={dm ? 'chosen' : ''}
          onClick={() =>
            select(
              -(users.find((u) => unread.has(-u.id))?.id ?? users.find((u) => u.id !== me.id)?.id ?? 0),
            )
          }
        >
          <MessageCircle />
          {[...unread].some((i) => i < 0) && <b className="dot" />}
        </button>
        <hr />
        <button className={!dm ? 'chosen server' : 'server'} title={server} onClick={() => select(1)}>
          <img src="/orbit.svg" alt={server} />
        </button>
        {me.owner && (
          <button title="Пригласить друзей" onClick={invite}>
            <UserRoundPlus />
          </button>
        )}
      </nav>
      <aside className="sidebar">
        <header>
          <strong>{dm ? 'Личные сообщения' : server}</strong>
          {me.owner && (
            <Icon title="Пригласить" onClick={invite}>
              <UserRoundPlus />
            </Icon>
          )}
        </header>
        <div className="scroll">
          {dm ? (
            <>
              <div className="label">Участники · {users.length - 1}</div>
              {users.filter((u) => u.id !== me.id).map(member)}
              {users.length === 1 && <p>Пока здесь только вы.</p>}
            </>
          ) : (
            <>
              {category(false)}
              {category(true)}
            </>
          )}
        </div>
        {call.joining !== 0 && (
          <div className="status">
            Подключение…{' '}
            <Icon title="Отмена" onClick={() => call.leave()}>
              <X />
            </Icon>
          </div>
        )}
        {voice && (
          <div className="status">
            <Volume2 />
            <strong>{voice.name}</strong>
            <Icon title="Покинуть звонок" danger onClick={() => call.leave()}>
              <PhoneOff />
            </Icon>
          </div>
        )}
        <div className="self">
          <Avatar user={me} online={connected} size={34} />
          <div>
            <strong>{me.name}</strong>
            <small>{connected ? 'В сети' : 'Подключение…'}</small>
          </div>
          {voice && (
            <>
              <Icon title="Микрофон" danger={call.muted} onClick={() => call.toggle('mic')}>
                {call.muted ? <MicOff /> : <Mic />}
              </Icon>
              <Icon
                title="Звук"
                danger={call.deaf}
                onClick={() => {
                  call.deaf = !call.deaf
                  call.update()
                }}
              >
                {call.deaf ? <HeadphoneOff /> : <Headphones />}
              </Icon>
            </>
          )}
          <Icon title="Настройки" onClick={() => setModal('settings')}>
            <Settings />
          </Icon>
        </div>
      </aside>
      <main>
        <header>
          <button aria-label="Меню" className="icon mobile" onClick={() => setView('menu')}>
            <Menu />
          </button>
          {dm ? <AtSign /> : <Hash />}
          <strong>{peer?.name || selected?.name || 'Личные сообщения'}</strong>
          <Icon
            title="Участники"
            active={members || view === 'people'}
            onClick={() => (innerWidth < 1100 ? setView('people') : setMembers(!members))}
          >
            <Users />
          </Icon>
        </header>
        {!connected && <div className="offline">Восстанавливаем соединение…</div>}
        <div className="content">
          <div className="conversation">
            <Audio call={call} />
            {voice && (
              <Stage
                call={call}
                users={roomUsers(voice.id)}
                me={me}
                presence={presence}
                name={voice.name}
              />
            )}
            {target !== 0 ? (
              <Chat
                key={target}
                target={target}
                name={peer?.name || selected?.name || ''}
                rev={(revisions[0] || 0) + (revisions[target] || 0)}
                users={users}
                me={me}
                invite={me.owner ? invite : undefined}
                notice={notice}
              />
            ) : (
              <div className="empty">
                <MessageCircle />
                <h2>Личные сообщения</h2>
                <p>Выберите собеседника из списка участников.</p>
                {me.owner && (
                  <button className="primary" onClick={invite}>
                    Пригласить друзей
                  </button>
                )}
              </div>
            )}
          </div>
          <aside className={'members ' + (members ? 'shown' : '')}>
            <div className="label">В сети · {count}</div>
            {users.filter((u) => presence.online[u.id]).map(member)}
            {users.length > count && (
              <>
                <div className="label">Не в сети · {users.length - count}</div>
                <div className="away">{users.filter((u) => !presence.online[u.id]).map(member)}</div>
              </>
            )}
          </aside>
        </div>
      </main>
      {modal && (
        <Dialog
          close={() => setModal('')}
          title={
            {
              invite: 'Пригласить друзей',
              settings: 'Мой аккаунт',
              voice: 'Голосовой канал',
              text: 'Текстовый канал',
            }[modal]
          }
        >
          {modal === 'invite' ? (
            <>
              <p>Отправьте ссылку одному другу. Она действует 24 часа и сработает один раз.</p>
              <input
                readOnly
                aria-label="Ссылка на сервер"
                value={link}
                placeholder="Создаём ссылку…"
                onFocus={(e) => e.target.select()}
              />
              <button
                className="primary wide"
                disabled={!link}
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(link)
                    setCopied(true)
                  } catch {
                    notice('Выделите ссылку и скопируйте вручную')
                  }
                }}
              >
                {copied ? (
                  <>
                    <Check />
                    Скопировано
                  </>
                ) : (
                  <>
                    <Copy />
                    Скопировать ссылку
                  </>
                )}
              </button>
              <button className="textBtn" onClick={invite}>
                Ещё одна ссылка
              </button>
            </>
          ) : modal === 'settings' ? (
            <>
              <div className="userCard">
                <Avatar user={me} size={48} />
                <div>
                  <strong>{me.name}</strong>
                  <p>
                    {me.owner ? 'Владелец' : 'Участник'} · {server}
                  </p>
                </div>
              </div>
              <button
                className="primary wide"
                onClick={async () => {
                  try {
                    await api('logout', {})
                    location.replace('/')
                  } catch (e) {
                    notice(problem(e))
                  }
                }}
              >
                <LogOut />
                Выйти из аккаунта
              </button>
            </>
          ) : (
            <form onSubmit={create}>
              <label>
                Название
                <input name="name" placeholder="Название канала" required maxLength={32} autoFocus />
              </label>
              <button className="primary wide">Создать канал</button>
            </form>
          )}
          {toast && <p role="alert">{toast}</p>}
        </Dialog>
      )}
      {toast && !modal && (
        <div className="toast" role="status">
          {toast}
        </div>
      )}
    </div>
  )
}
function App() {
  const [state, set] = useState<State>(),
    [error, fail] = useState(false)
  async function load() {
    set(await api<State>('state'))
    fail(false)
  }
  useEffect(() => {
    load().catch(() => fail(true))
  }, [])
  if (!state)
    return (
      <div className="empty">
        {error ? (
          <button className="primary" onClick={() => location.reload()}>
            Повторить подключение
          </button>
        ) : (
          <Orbit />
        )}
      </div>
    )
  return state.me ? (
    <Workspace state={state} reload={load} />
  ) : (
    <Login setup={!!state.setup} reload={load} />
  )
}
createRoot(document.getElementById('root')!).render(<App />)
