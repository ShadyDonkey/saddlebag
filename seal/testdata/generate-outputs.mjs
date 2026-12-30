/**
 * Didn't want to generate the test outputs with the library directly and wanted to test with a known, good
 * implementation first. So I opted for NodeJS since it's what I know.
 */

import {createCipheriv, hkdfSync, randomBytes} from "node:crypto";


const key = "test-only-key-do-not-use-anywhere-0"
const purpose = "myapp/oauth-tokens"
const label = "users.access_token:4"
const input = "this is test input"

for (const salt of ["", "test-only-salt"]) {
    const derived = Buffer.from(hkdfSync("sha256", key, salt, `saddlebag/seal/1/${purpose}`, 32))
    const nonce = randomBytes(12);
    const cipher = createCipheriv("aes-256-gcm", derived, nonce);

    cipher.setAAD(Buffer.from(label));

    const encrypted = Buffer.concat([cipher.update(input), cipher.final()]);
    const sealed = Buffer.concat([Buffer.from([1]), nonce, encrypted, cipher.getAuthTag()]);

    console.log(salt ? "with salt:" : "no salt:  ", sealed.toString("hex"));
}