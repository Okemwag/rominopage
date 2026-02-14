import Script from 'next/script';

interface StructuredDataProps {
    type?: 'organization' | 'website' | 'product' | 'article';
}

export function StructuredData({ type = 'organization' }: StructuredDataProps) {
    const organizationSchema = {
        '@context': 'https://schema.org',
        '@type': 'Organization',
        name: 'Romino',
        url: 'https://romino.xyz',
        logo: 'https://romino.xyz/icons/icon.png',
        description: 'AI agents that predict and resolve customer issues before they complain. Zero tickets, zero surveys—just invisible, autonomous satisfaction.',
        foundingDate: '2024',
        sameAs: [
            'https://twitter.com/romino',
            'https://linkedin.com/company/romino',
            'https://github.com/romino',
        ],
        contactPoint: {
            '@type': 'ContactPoint',
            contactType: 'Customer Support',
            email: 'support@romino.xyz',
        },
    };

    const websiteSchema = {
        '@context': 'https://schema.org',
        '@type': 'WebSite',
        name: 'Romino',
        url: 'https://romino.xyz',
        description: 'AI agents for predictive customer satisfaction and autonomous issue resolution',
        potentialAction: {
            '@type': 'SearchAction',
            target: {
                '@type': 'EntryPoint',
                urlTemplate: 'https://romino.xyz/search?q={search_term_string}',
            },
            'query-input': 'required name=search_term_string',
        },
    };

    const softwareSchema = {
        '@context': 'https://schema.org',
        '@type': 'SoftwareApplication',
        name: 'Romino',
        applicationCategory: 'BusinessApplication',
        operatingSystem: 'Web',
        offers: {
            '@type': 'Offer',
            price: '29',
            priceCurrency: 'USD',
            priceValidUntil: '2025-12-31',
        },
        aggregateRating: {
            '@type': 'AggregateRating',
            ratingValue: '4.8',
            ratingCount: '127',
        },
        description: 'AI agents that predict and resolve customer issues before they complain',
    };

    const breadcrumbSchema = {
        '@context': 'https://schema.org',
        '@type': 'BreadcrumbList',
        itemListElement: [
            {
                '@type': 'ListItem',
                position: 1,
                name: 'Home',
                item: 'https://romino.xyz',
            },
        ],
    };

    const schemas = [organizationSchema, websiteSchema, softwareSchema, breadcrumbSchema];

    return (
        <>
            {schemas.map((schema, index) => (
                <Script
                    key={index}
                    id={`structured-data-${index}`}
                    type="application/ld+json"
                    dangerouslySetInnerHTML={{ __html: JSON.stringify(schema) }}
                />
            ))}
        </>
    );
}
