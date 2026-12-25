import { useCallback, useEffect, useState } from 'react';
import { FFmpegService } from '../api/localai/internal/api';
import type { Status } from '../api/localai/internal/ffmpeg';
import { CallError, messageOf, unwrap } from './call';
import { useAppEvent } from './use-app-event';

/** The program for recordings that the system cannot read. It may be on its way already, asked for on another page. now is null until Go has answered. */
export function useFFmpeg() {
  const [now, setNow] = useState<Status | null>(null);
  const [why, setWhy] = useState('');
  useAppEvent('ffmpeg.state', setNow);
  const look = useCallback(() => unwrap(FFmpegService.Status(), null).then(setNow, (error: unknown) => setWhy(messageOf(error))), []);
  useEffect(() => void look(), [look]);
  const fetch = async () => {
    setWhy('');
    setNow((old) => old && { ...old, fetching: true, done: 0 });
    try {
      await unwrap(FFmpegService.Fetch(), false);
    } catch (error) {
      const code = error instanceof CallError ? error.code : '';
      if (code === 'ffmpeg_busy') return;
      setNow((old) => old && { ...old, fetching: false });
      if (code !== 'stopped') setWhy(messageOf(error));
    }
  };
  return { now, why, look, fetch, stop: () => void FFmpegService.Stop() };
}
