import Link from "next/link";
import { EARLY_ACCESS_HREF } from "@/constants";
import Container from "../global/container";
import Icons from "../global/icons";

const Footer = () => {
    return (
        <footer className="flex flex-col relative items-center justify-center border-t border-foreground/5 pt-16 pb-8 px-6 lg:px-8 w-full max-w-6xl mx-auto lg:pt-32">
            <div className="grid gap-8 xl:grid-cols-3 xl:gap-8 w-full">
                <Container>
                    <div className="flex flex-col items-start justify-start md:max-w-[200px]">
                        <div className="flex items-center gap-2">
                            <Icons.icon className="w-auto h-5" />
                            <span className="text-base md:text-lg font-medium text-foreground">
                                SalesFlow
                            </span>
                        </div>
                        <p className="text-muted-foreground mt-4 text-sm text-start">
                            The WhatsApp-first sales CRM for African businesses.
                        </p>
                    </div>
                </Container>

                <div className="grid-cols-2 gap-8 grid mt-16 xl:col-span-2 xl:mt-0">
                    <div className="md:grid md:grid-cols-2 md:gap-8">
                        <Container delay={0.1} className="h-auto">
                            <div>
                                <h3 className="text-base font-medium text-foreground">
                                    Product
                                </h3>
                                <ul className="mt-4 text-sm text-muted-foreground space-y-4">
                                <li className="mt-2">
                                    <Link href="#features" className="link hover:text-foreground transition-all duration-300">
                                        Features
                                    </Link>
                                </li>
                                <li className="mt-2">
                                    <Link href="#dashboard" className="link hover:text-foreground transition-all duration-300">
                                        Dashboard
                                    </Link>
                                </li>
                                <li className="mt-2">
                                    <Link href="#channels" className="link hover:text-foreground transition-all duration-300">
                                        Channels
                                    </Link>
                                </li>
                                <li className="mt-2">
                                    <Link href="#pricing" className="link hover:text-foreground transition-all duration-300">
                                        Pricing
                                    </Link>
                                </li>
                                </ul>
                            </div>
                        </Container>
                        <Container delay={0.2} className="h-auto">
                            <div className="mt-10 md:mt-0 flex flex-col">
                                <h3 className="text-base font-medium text-foreground">
                                    Industries
                                </h3>
                                <ul className="mt-4 text-sm text-muted-foreground space-y-4">
                                <li className="mt-2">Real estate</li>
                                <li className="mt-2">Insurance</li>
                                <li className="mt-2">Motor dealers</li>
                                <li className="mt-2">Solar &amp; energy</li>
                                </ul>
                            </div>
                        </Container>
                    </div>
                    <div className="md:grid md:grid-cols-2 md:gap-8">
                        <Container delay={0.3} className="h-auto">
                            <div>
                                <h3 className="text-base font-medium text-foreground">
                                    Channels
                                </h3>
                                <ul className="mt-4 text-sm text-muted-foreground space-y-4">
                                <li className="mt-2">WhatsApp Business</li>
                                <li className="mt-2">Facebook &amp; Instagram</li>
                                <li className="mt-2">Email &amp; SMS</li>
                                <li className="mt-2">M-Pesa</li>
                                </ul>
                            </div>
                        </Container>
                        <Container delay={0.4} className="h-auto">
                            <div className="mt-10 md:mt-0 flex flex-col">
                                <h3 className="text-base font-medium text-foreground">
                                    Company
                                </h3>
                                <ul className="mt-4 text-sm text-muted-foreground space-y-4">
                                <li className="mt-2">
                                    <Link href={EARLY_ACCESS_HREF} className="link hover:text-foreground transition-all duration-300">
                                        Get early access
                                    </Link>
                                </li>
                                </ul>
                            </div>
                        </Container>
                    </div>
                </div>
            </div>

            <Container delay={0.5} className="w-full relative mt-12 lg:mt-20">
                <div className="mt-8 md:flex md:items-center justify-center footer w-full">
                    <p className="text-sm text-muted-foreground mt-8 md:mt-0">
                        &copy; {new Date().getFullYear()} SalesFlow. All rights reserved.
                    </p>
                </div>
            </Container>
        </footer>
    )
};

export default Footer
