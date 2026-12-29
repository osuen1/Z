import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from 'react'
import {
  ChevronDown,
  ChevronUp,
  Hash,
  Maximize2,
  Mic,
  MicOff,
  MonitorUp,
  Pencil,
  PhoneOff,
  SendHorizontal,
  Smile,
  SmilePlus,
  Trash2,
  UserRoundPlus,
  Video,
  VideoOff,
  X,
} from 'lucide-react'
import { api, problem, type Presence, type Message, type User } from './api'
import { Avatar, Icon } from './main'
import { Call } from './call'

function Track({
  track,
  video = false,
  muted = false,
  mirror = false,
}: {
  track: MediaStreamTrack
  video?: boolean
  muted?: boolean
  mirror?: boolean
}) {
  const ref = useRef<HTMLVideoElement>(null)
  const [blocked, setBlocked] = useState(false)
  useEffect(() => {
    const el = ref.current!
    el.srcObject = new MediaStream([track])
    el.play().catch(() => {
      if (!video) setBlocked(true)
    })
    return () => {
      el.srcObject = null
    }
  }, [track])
  return video ? (
    <video muted ref={ref} playsInline autoPlay className={mirror ? 'mirror' : ''} />
  ) : (
    <>
      <audio muted={muted} ref={ref} autoPlay />
      {blocked && (
        <button className="enableSound" onClick={() => ref.current?.play().then(() => setBlocked(false))}>
          Включить звук
        </button>
      )}
    </>
  )
}
export function Audio({ call }: { call: Call }) {
  return (
    <>
      {[...call.peers].map(
        ([id, p]) => p.tracks[0] && <Track key={id} track={p.tracks[0]} muted={call.deaf} />,
      )}
    </>
  )
}
export function Stage({
  call,
  users,
  me,
  presence,
  name,
}: {
  call: Call
  users: User[]
  me: User
  presence: Presence
  name: string
}) {
  const [fold, setFold] = useState(false)
  const [expanded, expand] = useState('')
  function tile(u: User, screen: boolean) {
    const media = u.id === me.id ? call.media : call.peers.get(u.id)?.tracks
    const status = presence.voice[u.id]
    const track = media?.[screen ? 2 : 1],
      key = u.id + (screen ? 's' : 'v')
    const visible = screen || status.camera
    return (
      <div key={key} className={'tile ' + (expanded === key ? 'expanded' : '')}>
        {visible && track ? (
          <Track video track={track} mirror={!screen && u.id === me.id} />
        ) : (
          <Avatar user={u} size={52} />
        )}
        <span>
          {status.muted && <MicOff />}
          {u.name}
          {screen ? ' · Экран' : ''}
        </span>
        {visible && (
          <Icon
            title={expanded === key ? 'Свернуть' : 'Развернуть'}
            onClick={() => expand(expanded === key ? '' : key)}
          >
            {expanded === key ? <X /> : <Maximize2 />}
          </Icon>
        )}
      </div>
    )
  }
  return (
    <section className="stage">
      {!fold && (
        <div className="tiles">
          {users.filter((u) => presence.voice[u.id].screen).map((u) => tile(u, true))}
          {users.map((u) => tile(u, false))}
        </div>
      )}
      <div className="bar">
        <strong>
          {name} · {users.length}/6
        </strong>
        <Icon
          title={call.muted ? 'Включить микрофон' : 'Выключить микрофон'}
          danger={call.muted}
          onClick={() => call.toggle('mic')}
        >
          {call.muted ? <MicOff /> : <Mic />}
        </Icon>
        <Icon
          title={call.media[1] ? 'Выключить камеру' : 'Включить камеру'}
          active={!!call.media[1]}
          onClick={() => call.toggle('camera')}
        >
          {call.media[1] ? <Video /> : <VideoOff />}
        </Icon>
        <Icon
          title={call.media[2] ? 'Остановить показ' : 'Показать экран'}
          active={!!call.media[2]}
          onClick={() => call.toggle('screen')}
        >
          <MonitorUp />
        </Icon>
        <Icon title="Отключиться" danger onClick={() => call.leave()}>
          <PhoneOff />
        </Icon>
        <Icon title={fold ? 'Показать звонок' : 'Свернуть звонок'} onClick={() => setFold(!fold)}>
          {fold ? <ChevronDown /> : <ChevronUp />}
        </Icon>
      </div>
    </section>
  )
}

const emojis = ['❤️', '👍', '😂', '🔥', '👀', '🎉']
const day = (ms: number) =>
  new Date(ms).toLocaleDateString('ru-RU', { day: 'numeric', month: 'long', year: 'numeric' })
const time = (ms: number) =>
  new Date(ms).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
type Props = {
  target: number
  name: string
  rev: number
  users: User[]
  me: User
  invite?(): void
  notice: (msg: string) => void
}
export function Chat({ target, name, rev, users, me, invite, notice }: Props) {
  const [list, setList] = useState<Message[]>([]),
    [loading, start] = useState(true),
    [more, setMore] = useState(false)
  const [draft, setDraft] = useState(''),
    [edit, setEdit] = useState(0),
    [picker, pick] = useState(-1),
    [busy, setBusy] = useState(false)
  const history = useRef<HTMLDivElement>(null),
    input = useRef<HTMLTextAreaElement>(null)
  const pages = useRef(1),
    older = useRef(false),
    anchor = useRef(0),
    follow = useRef(true)
  const [version, refresh] = useState(0)
  const path = 'messages?target=' + target
  useEffect(() => {
    let stopped = false
    async function load() {
      const messages: Message[] = []
      let page: Message[] = []
      for (let i = 0; i < pages.current; i++) {
        page = await api<Message[]>(path + '&before=' + (messages[0]?.id || 0))
        if (stopped) return
        messages.unshift(...page)
        if (page.length < 60) break
      }
      const el = history.current!
      if (older.current) anchor.current = el.scrollHeight - el.scrollTop
      else if (el.scrollHeight - el.scrollTop - el.clientHeight < 100) follow.current = true
      setList(messages)
      start(false)
      setMore(page.length === 60)
    }
    load().catch((e) => {
      if (!stopped) {
        notice(problem(e))
        start(false)
      }
    })
    return () => {
      stopped = true
    }
  }, [rev, version])
  useLayoutEffect(() => {
    const el = history.current!
    if (older.current) el.scrollTop = el.scrollHeight - anchor.current
    else if (follow.current) el.scrollTop = el.scrollHeight
    older.current = false
    follow.current = false
  }, [list])
  useLayoutEffect(() => {
    const el = input.current!
    el.style.height = 'auto'
    el.style.height = el.scrollHeight + 'px'
  }, [draft])
  async function send(e?: FormEvent) {
    e?.preventDefault()
    if (!draft.trim() || busy) return
    setBusy(true)
    try {
      await api(path, { body: draft, id: edit }, edit ? 'PATCH' : 'POST')
      follow.current = !edit
      setEdit(0)
      setDraft('')
      pick(-1)
      refresh((i) => i + 1)
    } catch (e) {
      notice(problem(e))
    } finally {
      setBusy(false)
      input.current?.focus()
    }
  }
  async function react(id: number, emoji: string) {
    pick(-1)
    if (!id) {
      setDraft((d) => d + emoji)
      input.current?.focus()
      return
    }
    try {
      await api('react?target=' + target, { id, emoji })
      refresh((i) => i + 1)
    } catch (e) {
      notice(problem(e))
    }
  }
  async function remove(id: number) {
    if (!confirm('Удалить сообщение?')) return
    try {
      await api(path, { id }, 'DELETE')
      refresh((i) => i + 1)
    } catch (e) {
      notice(problem(e))
    }
  }
  function emojiBox(id: number) {
    return (
      picker === id && (
        <div className="emojiBox">
          {emojis.map((e) => (
            <button type="button" key={e} onClick={() => react(id, e)}>
              {e}
            </button>
          ))}
        </div>
      )
    )
  }
  return (
    <>
      <div
        className="history"
        ref={history}
        onClick={(e) => {
          if (!(e.target as Element).closest('button')) pick(-1)
        }}
      >
        {!loading &&
          (more ? (
            <button
              className="textBtn"
              onClick={() => {
                older.current = true
                pages.current++
                refresh((i) => i + 1)
              }}
            >
              Показать более ранние сообщения
            </button>
          ) : (
            <div className="intro">
              {target > 0 ? (
                <>
                  <div className="landscape" />
                  <div className="hash">
                    <Hash />
                  </div>
                  <h2>Добро пожаловать в #{name}!</h2>
                  <p>Здесь начинается история канала.</p>
                  {invite && users.length === 1 && (
                    <button className="primary" onClick={invite}>
                      <UserRoundPlus />
                      Пригласить друзей
                    </button>
                  )}
                </>
              ) : (
                <>
                  <Avatar size={60} user={users.find((u) => u.id === -target) || me} />
                  <h2>{name}</h2>
                  <p>Начало вашей личной переписки.</p>
                </>
              )}
            </div>
          ))}
        {list.map((m, i) => {
          const u = users.find((u) => u.id === m.author) || { id: m.author, name: 'Участник', owner: false }
          const date = !i || day(m.created) !== day(list[i - 1].created)
          const group = !date && m.author === list[i - 1].author && m.created - list[i - 1].created < 300000
          return (
            <div key={m.id}>
              {date && (
                <div className="date">
                  {day(m.created) === day(Date.now()) ? 'Сегодня' : day(m.created)}
                </div>
              )}
              <article className={(group ? 'group ' : '') + (picker === m.id ? 'open' : '')}>
                {!group && <Avatar user={u} size={38} />}
                <div className="msg">
                  {!group && (
                    <div>
                      <strong>{u.name}</strong>
                      <time>{time(m.created)}</time>
                    </div>
                  )}
                  <div className="body">
                    {m.body}
                    {m.edited && <small> (изм.)</small>}
                  </div>
                  {Object.entries(m.reactions).map(([emoji, ids]) => (
                    <button
                      key={emoji}
                      className={'react ' + (ids.includes(me.id) ? 'mine' : '')}
                      onClick={() => react(m.id, emoji)}
                    >
                      {emoji} {ids.length}
                    </button>
                  ))}
                </div>
                <div className="actions">
                  <Icon title="Добавить реакцию" onClick={() => pick(picker === m.id ? -1 : m.id)}>
                    <SmilePlus />
                  </Icon>
                  {me.id === m.author && (
                    <>
                      <Icon
                        title="Редактировать"
                        onClick={() => {
                          setEdit(m.id)
                          setDraft(m.body)
                          input.current?.focus()
                        }}
                      >
                        <Pencil />
                      </Icon>
                      <Icon title="Удалить" danger onClick={() => remove(m.id)}>
                        <Trash2 />
                      </Icon>
                    </>
                  )}
                </div>
                {emojiBox(m.id)}
              </article>
            </div>
          )
        })}
      </div>
      {edit !== 0 && (
        <div className="editing">
          Редактирование
          <Icon
            title="Отменить"
            onClick={() => {
              setEdit(0)
              setDraft('')
            }}
          >
            <X />
          </Icon>
        </div>
      )}
      <form className="composer" onSubmit={send}>
        {emojiBox(0)}
        <button
          type="button"
          aria-label="Эмодзи"
          className="icon"
          onClick={() => pick(picker === 0 ? -1 : 0)}
        >
          <Smile />
        </button>
        <textarea
          ref={input}
          rows={1}
          placeholder={'Написать ' + (target > 0 ? 'в #' : '@') + name}
          value={draft}
          maxLength={4000}
          readOnly={busy}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault()
              send()
            }
          }}
        />
        <button className="send" disabled={busy || !draft.trim()} aria-label="Отправить">
          <SendHorizontal />
        </button>
      </form>
    </>
  )
}
