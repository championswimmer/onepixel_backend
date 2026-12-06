import { post, get, patch } from './client'
import type { LoginRequest, SignupRequest, UserResponse, UpdateUserRequest } from '../types'

export function loginUser(data: LoginRequest): Promise<UserResponse> {
  return post<UserResponse>('/users/login', data)
}

export function signupUser(data: SignupRequest): Promise<UserResponse> {
  return post<UserResponse>('/users/signup', data)
}

export function getMe(): Promise<UserResponse> {
  return get<UserResponse>('/users/me')
}

export function getUser(userId: number): Promise<UserResponse> {
  return get<UserResponse>(`/users/${userId}`)
}

export function updateUser(userId: number, data: UpdateUserRequest): Promise<UserResponse> {
  return patch<UserResponse>(`/users/${userId}`, data)
}
