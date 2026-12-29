export interface User {
  id: number;
  username: string;
  operator: boolean;
  created_at: string;
  last_seen_at: string;
}

export interface SongSummary {
  slug: string;
  title: string;
  artist: string;
  folder: string;
  instrument: string;
  owner: string;
  source: string;
  keySig: string;
  vfKey?: string;
  bpm: number;
  bars: number;
  size_bytes: number;
  builtin: boolean;
  bestAcc: number;
  shared_with?: string[];
  updated_at: string;
}

export interface DynamicMark {
  beat: number;
  mark: string;
  touch: string;
}

export interface ChordMark {
  beat: number;
  label: string;
}

export interface PedalSpan {
  start: number;
  end: number;
}

export interface TimeSigChange {
  bar: number;
  timeSig: string;
}

export interface KeySigChange {
  bar: number;
  vfKey: string;
  keySig?: string;
}

export interface NoteEvent {
  id: number;
  start: number;
  dur: number;
  midi: number;
  hand: "R" | "L";
  vel: number;
  sp: string;
  course?: number;
  hit: boolean;
  played: boolean;
}

export interface SongPayload {
  slug: string;
  title: string;
  artist: string;
  folder: string;
  instrument: string;
  source: string;
  keySig: string;
  vfKey?: string;
  timeSig?: string;
  timeSigMap?: TimeSigChange[];
  keySigMap?: KeySigChange[];
  maqam?: string;
  bpm: number;
  tempoMap?: [number, number][];
  dynamics?: DynamicMark[];
  bars: number;
  chords: ChordMark[];
  pedals: PedalSpan[];
  notes: NoteEvent[];
}

export interface PracticeSession {
  id: number;
  slug: string;
  song: string;
  mode: string;
  hand: string;
  pedal: boolean;
  speed: number;
  acc: number;
  notes_hit: number;
  notes_total: number;
  inst: string;
  duration_sec: number;
  created_at: string;
}

export interface SongMastery {
  slug: string;
  title: string;
  rh: number;
  lh: number;
  both: number;
  pedal: number;
  oud?: number;
  topSpeed: number;
}

export interface HistorySummary {
  streak_days: number;
  today_min: number;
  avg_accuracy: number;
  total_min: number;
  heatmap: { date: string; min: number }[];
  mastery: SongMastery[];
  sessions: PracticeSession[];
}

export interface PasskeyItem {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string;
}

export interface DeviceItem {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string;
  last_action: string;
}

export interface OperatorOverview {
  users: {
    username: string;
    operator: boolean;
    songs: number;
    stored_bytes: number;
    practice_min: number;
    last_seen_at: string;
  }[];
  invites: {
    code: string;
    for: string;
    operator: boolean;
    inviter: string;
    created_at: string;
    expires_at: string;
  }[];
  songs: SongSummary[];
  disk: { used_bytes: number; total_bytes: number };
  build: { number: string; commit: string };
  domain: string;
  demo: boolean;
}
