export interface UserDTO {
  id: string
  email: string
  username: string
  created_at: string
}

export interface AuthResponse {
  user: UserDTO
}

export interface BBox {
  x: number
  y: number
  w: number
  h: number
}

export type PhotoStatus = 'scanning' | 'needs_tagging' | 'ready' | 'scan_failed'
export type FaceStatus = 'untagged' | 'tagged' | 'ignored'
export type FaceSource = 'detected' | 'manual'

export interface FaceSuggestion {
  person_id: string
  person_name: string
  score: number
}

export interface Face {
  face_id: string
  bbox: BBox
  confidence: number
  source: FaceSource
  status: FaceStatus
  person_id?: string
  person_name?: string
  person_name_normalized?: string
  suggested_person?: FaceSuggestion | null
  updated_at: string
}

export interface Photo {
  id: string
  original_filename: string
  content_type: string
  file_size: number
  width: number
  height: number
  status: PhotoStatus
  scan_error?: string | null
  faces: Face[]
  untagged_count: number
  version: number
  uploaded_at: string
  scanned_at?: string | null
  updated_at: string
}

export interface PhotoSummaryDTO {
  id: string
  original_filename: string
  width: number
  height: number
  status: PhotoStatus
  face_count: number
  untagged_count: number
  tagged_names: string[]
  uploaded_at: string
}

export interface PhotoListResponse {
  items: PhotoSummaryDTO[]
  total: number
  needs_tagging_count: number
  page: number
  limit: number
}

export interface BatchUploadResponse {
  uploaded: PhotoSummaryDTO[]
  rejected: { filename: string; reason: string }[]
}

export interface Person {
  id: string
  display_name: string
  normalized_name: string
  photo_count: number
}

export interface SearchResponse {
  query: string
  parsed_names: string[]
  matched_people: Person[]
  items: PhotoSummaryDTO[]
  total: number
  page: number
  limit: number
}

export interface ApiErrorBody {
  error: {
    code: string
    message: string
    existing_person?: Person
  }
}
