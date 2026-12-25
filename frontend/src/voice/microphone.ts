import type { TextKey } from '../lib/translate';

const RATE = 16_000;

export class MicrophoneError extends Error {
  constructor(readonly text: TextKey) {
    super(text);
  }
}

export type Microphone = { close: () => void };

const WARM_UP = 2000; // a microphone that is switched off gives only zeros; the meter then tells that nothing is heard

/**
 * Opens the microphone; the system asks the person the first time. Nothing is recorded to the disk.
 * It is ready when real sound comes in, not when it is connected: a microphone needs a moment to wake up.
 */
export async function openMicrophone(onFrame: (frame: Float32Array) => void, onLost: () => void): Promise<Microphone> {
  if (!navigator.mediaDevices?.getUserMedia) throw new MicrophoneError('voice.no_support');
  // Both take a while, so they start together.
  const context = new AudioContext({ sampleRate: RATE });
  const loaded = context.audioWorklet.addModule('/microphone-worklet.js');
  loaded.catch(() => undefined); // looked at below
  const run = () => void context.resume().catch(() => undefined); // may stay open for long, so nothing waits for it
  run();
  let stream: MediaStream | null = null;
  const close = () => {
    stream?.getTracks().forEach((track) => track.stop());
    if (context.state !== 'closed') void context.close();
  };
  try {
    // Echo cancelling is off: on a Mac it makes the sound of all other apps quieter.
    stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: false, noiseSuppression: true, autoGainControl: true } });
  } catch (error) {
    close();
    const name = error instanceof DOMException ? error.name : '';
    throw new MicrophoneError(name === 'NotAllowedError' ? 'voice.denied' : name === 'NotFoundError' || name === 'OverconstrainedError' ? 'voice.no_microphone' : 'voice.busy');
  }
  try {
    await loaded;
    const tap = new AudioWorkletNode(context, 'microphone', { numberOfOutputs: 0, channelCount: 1, channelCountMode: 'explicit' });
    const awake = new Promise<void>((resolve) => {
      setTimeout(resolve, WARM_UP);
      tap.port.onmessage = ({ data }: MessageEvent<Float32Array>) => {
        onFrame(data);
        if (data.some((sample) => sample !== 0)) resolve();
      };
    });
    context.createMediaStreamSource(stream).connect(tap);
    run(); // the first try may have been refused while the system was asking
    await awake;
  } catch {
    close();
    throw new MicrophoneError('voice.busy');
  }
  stream.getAudioTracks()[0]?.addEventListener('ended', onLost); // unplugged; not sent when we stop it ourselves
  return { close };
}
