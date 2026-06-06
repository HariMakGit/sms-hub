import { apiFetch } from './client';

export interface SendRequest {
  to: string;
  from: string;
  text: string;
  encoding?: string;
}

export interface SendResult {
  message_uuid: string;
  status: string;
}

export const sendMessage = (req: SendRequest) =>
  apiFetch<SendResult>('/v2/messages', {
    method: 'POST',
    body: JSON.stringify(req),
  });

export const sendBatch = (messages: SendRequest[]) =>
  apiFetch<{ results: SendResult[] }>('/v2/messages/batch', {
    method: 'POST',
    body: JSON.stringify({ messages }),
  });

export const getMessageStatus = (uuid: string) =>
  apiFetch<{
    message_uuid: string;
    status: string;
    source_addr: string;
    destination_addr: string;
    submitted_at_ms: number;
    done_at_ms: number;
    error_code: string;
  }>(`/v2/messages/${uuid}`);
