import { api, type Presence } from './api'

type Signal = { sdp?: RTCSessionDescriptionInit; candidate?: RTCIceCandidateInit }
type Peer = {
  pc: RTCPeerConnection
  tracks: (MediaStreamTrack | null)[]
  pending: RTCIceCandidateInit[]
}
export type Packet = {
  type: string
  from: number
  room: number
  target: number
  fresh: boolean
  message: string
  data: Signal
} & Presence
export type Device = 'mic' | 'camera' | 'screen'
const slots = { mic: 0, camera: 1, screen: 2 }

export class Call {
  room = 0
  joining = 0
  peers = new Map<number, Peer>()
  media: (MediaStreamTrack | null)[] = [null, null, null]
  muted = true
  deaf = false
  ice: RTCIceServer[] = []
  busy = new Set<Device>()
  generation = 0
  constructor(
    public id: number,
    public send: (v: unknown) => void,
    public update: () => void,
    public notice: (s: string) => void,
  ) {}
  async capture(device: Device) {
    const md = navigator.mediaDevices
    if (!md) throw Error('Для звонков откройте сайт через HTTPS или localhost')
    if (device === 'screen' && !md.getDisplayMedia) throw Error('Браузер не поддерживает показ экрана')
    const stream =
      device === 'screen'
        ? await md.getDisplayMedia({ video: { frameRate: 15 }, audio: false })
        : await md.getUserMedia(
            device === 'mic'
              ? { audio: { echoCancellation: true, noiseSuppression: true } }
              : { video: { width: { ideal: 640 }, height: { ideal: 360 }, frameRate: { ideal: 24 } } },
          )
    return stream.getTracks()[0]
  }
  async join(room: number) {
    if (this.room === room || this.joining) return
    if (!window.RTCPeerConnection || !navigator.mediaDevices)
      return this.notice('Звонки доступны в современном браузере через HTTPS или localhost')
    this.leave()
    this.joining = room
    this.update()
    const generation = this.generation
    try {
      this.ice = await api<RTCIceServer[]>('ice')
      if (generation !== this.generation) return
      try {
        const track = await this.capture('mic')
        if (generation !== this.generation) {
          track.stop()
          return
        }
        this.setTrack('mic', track)
      } catch {
        if (generation !== this.generation) return
        this.notice('Микрофон недоступен. Вы подключились как слушатель')
      }
      this.send({ type: 'join', room, muted: this.muted })
    } catch {
      if (generation === this.generation) {
        this.leave()
        this.notice('Не удалось подключиться к комнате')
      }
    }
  }
  leave(tell = true) {
    if (tell && (this.room || this.joining)) this.send({ type: 'leave' })
    this.generation++
    for (const p of this.peers.values()) p.pc.close()
    this.peers.clear()
    for (const t of this.media) t?.stop()
    this.media = [null, null, null]
    this.muted = true
    this.deaf = false
    this.room = this.joining = 0
    this.update()
  }
  announce() {
    if (this.room)
      this.send({ type: 'media', muted: this.muted, camera: !!this.media[1], screen: !!this.media[2] })
    this.update()
  }
  setTrack(device: Device, track: MediaStreamTrack | null) {
    const idx = slots[device]
    this.media[idx]?.stop()
    this.media[idx] = track
    if (device === 'mic') this.muted = !track
    if (track)
      track.onended = () => {
        if (this.media[idx] === track) this.setTrack(device, null)
      }
    for (const { pc } of this.peers.values()) {
      const tx = pc.getTransceivers()[idx]
      if (tx) tx.sender.replaceTrack(track).catch(() => this.notice('Не удалось переключить устройство'))
    }
    this.announce()
  }
  async toggle(device: Device) {
    if (!this.room || this.busy.has(device)) return
    const idx = slots[device],
      track = this.media[idx]
    if (track) {
      if (device === 'mic') {
        this.muted = !this.muted
        track.enabled = !this.muted
        this.announce()
      } else this.setTrack(device, null)
      return
    }
    const generation = this.generation
    this.busy.add(device)
    try {
      const t = await this.capture(device)
      if (this.generation !== generation) {
        t.stop()
        return
      }
      this.setTrack(device, t)
    } catch (e) {
      if (device === 'screen' && e instanceof DOMException && e.name === 'NotAllowedError') return
      this.notice(
        device === 'screen' ? 'Показ экрана недоступен' : 'Проверьте устройство и разрешения браузера',
      )
    } finally {
      this.busy.delete(device)
    }
  }
  async onPacket(p: Packet) {
    switch (p.type) {
      case 'joined':
        if (p.room === this.joining) {
          this.room = p.room
          this.joining = 0
          this.update()
        }
        break
      case 'denied':
        this.leave(false)
        this.notice(p.message)
        break
      case 'presence':
        if (!this.room) return
        for (const [id, peer] of this.peers) {
          if (p.voice[id]?.room !== this.room) {
            peer.pc.close()
            this.peers.delete(id)
          }
        }
        for (const id of Object.keys(p.voice).map(Number)) {
          if (id !== this.id && p.voice[id].room === this.room && !this.peers.has(id)) this.connect(id)
        }
        this.update()
        break
      case 'signal':
        if (!this.room || p.room !== this.room) return
        const peer = this.peers.get(p.from)
        if (!peer) return
        const { pc, pending } = peer
        try {
          if (p.data.sdp) {
            await pc.setRemoteDescription(p.data.sdp)
            if (p.data.sdp.type === 'offer') {
              await this.attach(pc)
              await pc.setLocalDescription(await pc.createAnswer())
              this.signal(p.from, pc, { sdp: pc.localDescription! })
            }
            for (const candidate of pending.splice(0)) await pc.addIceCandidate(candidate)
          } else if (p.data.candidate) {
            if (!pc.remoteDescription) pending.push(p.data.candidate)
            else await pc.addIceCandidate(p.data.candidate)
          }
        } catch {
          if (pc.signalingState !== 'closed')
            this.notice('Не удалось согласовать звонок. Перезайдите в комнату')
        }
    }
  }
  signal(to: number, pc: RTCPeerConnection, data: Signal) {
    if (this.peers.get(to)?.pc === pc) this.send({ type: 'signal', room: this.room, to, data })
  }
  // Keep three negotiated tracks so camera and desktop can coexist without renegotiation.
  async attach(pc: RTCPeerConnection) {
    await Promise.all(
      pc.getTransceivers().map((tx, i) => {
        tx.direction = 'sendrecv'
        return tx.sender.replaceTrack(this.media[i])
      }),
    )
  }
  async connect(id: number) {
    try {
      const pc = new RTCPeerConnection({ iceServers: this.ice })
      const peer: Peer = { pc, tracks: [], pending: [] }
      this.peers.set(id, peer)
      pc.onicecandidate = ({ candidate }) => {
        if (candidate) this.signal(id, pc, { candidate: candidate.toJSON() })
      }
      pc.onconnectionstatechange = () => {
        if (pc.connectionState === 'failed') this.notice('Нет связи с участником. Проверьте настройки TURN')
        this.update()
      }
      pc.ontrack = ({ track, transceiver }) => {
        peer.tracks[pc.getTransceivers().indexOf(transceiver)] = track
        this.update()
      }
      if (this.id < id) {
        for (const kind of ['audio', 'video', 'video']) pc.addTransceiver(kind, { direction: 'sendrecv' })
        await this.attach(pc)
        await pc.setLocalDescription(await pc.createOffer())
        this.signal(id, pc, { sdp: pc.localDescription! })
      }
    } catch {
      if (this.room) this.notice('Не удалось установить соединение')
    }
  }
}
