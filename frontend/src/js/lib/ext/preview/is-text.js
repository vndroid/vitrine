const win = global.window;
// enough for five packets of a video, see below
const headLength = 1024;


const readHead = async href => {
    const controller = new win.AbortController();
    const response = await win.fetch(href, {headers: {Range: `bytes=0-${headLength - 1}`}, signal: controller.signal});
    if (!response.ok) {
        throw new Error(String(response.status));
    }
    const reader = response.body.getReader();
    const head = [];
    let isDone = false;
    while (!isDone && head.length < headLength) {
        const {done, value} = await reader.read();
        isDone = done;
        head.push(...(value || []).slice(0, headLength));
    }
    controller.abort(); // some proxies ignore the range and send the whole file
    return head.slice(0, headLength);
};

// Tells source code (TypeScript, or a translation of Qt) from a video, both
// use the extension .ts. Text has no control characters. Each packet of a
// video, 188 bytes, has some: at least the counter in its header.
const isText = async item => {
    if (item.size === 0) {
        return true;
    }
    const head = await readHead(item.absHref);
    const isUtf16 = head[0] === 0xff && head[1] === 0xfe || head[0] === 0xfe && head[1] === 0xff;
    // tab, line feed, vertical tab, form feed, carriage return
    return isUtf16 || head.every(byte => byte >= 32 && byte !== 127 || byte >= 9 && byte <= 13);
};


export default isText;
