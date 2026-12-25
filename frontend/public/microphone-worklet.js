// Runs beside the page and hands over the sound of the microphone in frames of 20 ms.
class Microphone extends AudioWorkletProcessor {
  frame = new Float32Array(320);
  at = 0;

  process([[channel] = []]) {
    for (const sample of channel ?? []) {
      this.frame[this.at++] = sample;
      if (this.at === this.frame.length) {
        this.port.postMessage(this.frame, [this.frame.buffer]);
        this.frame = new Float32Array(320);
        this.at = 0;
      }
    }
    return true;
  }
}
registerProcessor('microphone', Microphone);
