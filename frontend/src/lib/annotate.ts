/**
 * Open the annotation modal over a pasted image, and wait for its answer.
 *
 * Mounted separately, on `body`, not inside each editor: pasting an image
 * happens in a thread's document, a bubble's brief and a note's body, and the
 * modal has to be the same in all three. Same argument `attach.ts` makes for
 * "what a pasted image is".
 */
import { mount, unmount } from 'svelte';
import AnnotateImage from '../components/AnnotateImage.svelte';

/** The image to paste — the original or the annotated one — or nothing if cancelled. */
export function annotate(file: File): Promise<File | null> {
  return new Promise((resolve) => {
    const app = mount(AnnotateImage, {
      target: document.body,
      props: {
        file,
        ondone: (out: File | null) => {
          resolve(out);
          // After the dialog closes: unmounting it inside its own handler
          // leaves Zag closing something that no longer exists.
          setTimeout(() => unmount(app), 0);
        },
      },
    });
  });
}
