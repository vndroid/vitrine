import server from './server.js';

const {request} = server;
const config = {
    // rejects without the answer of vitrine, like without a connection
    _update: query => request(query).then(resp => {
        if (!resp || !resp.options) {
            throw new Error('no-config');
        }
        return Object.assign(config, resp);
    })
};

export default config;
