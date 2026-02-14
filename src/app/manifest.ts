import { MetadataRoute } from 'next';

export default function manifest(): MetadataRoute.Manifest {
    return {
        name: 'Romino - AI Agents for Customer Satisfaction',
        short_name: 'Romino',
        description: 'AI agents that predict and resolve customer issues before they complain. Zero tickets, zero surveys—just invisible, autonomous satisfaction.',
        start_url: '/',
        display: 'standalone',
        background_color: '#0a0a0f',
        theme_color: '#3b82f6',
        icons: [
            {
                src: '/icons/icon.png',
                sizes: 'any',
                type: 'image/png',
            },
            {
                src: '/icons/icon-dark.png',
                sizes: 'any',
                type: 'image/png',
            },
        ],
    };
}
