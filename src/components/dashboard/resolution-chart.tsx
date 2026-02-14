"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { motion } from "framer-motion";
import { Area, AreaChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

const data = [
    { name: "Mon", resolutions: 32, predicted: 28 },
    { name: "Tue", resolutions: 45, predicted: 38 },
    { name: "Wed", resolutions: 38, predicted: 35 },
    { name: "Thu", resolutions: 52, predicted: 48 },
    { name: "Fri", resolutions: 48, predicted: 42 },
    { name: "Sat", resolutions: 35, predicted: 30 },
    { name: "Sun", resolutions: 47, predicted: 45 },
];

const ResolutionChart = () => {
    return (
        <motion.div
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.3, delay: 0.4 }}
            className="lg:col-span-4"
        >
            <Card>
                <CardHeader>
                    <CardTitle>Resolution Activity</CardTitle>
                    <CardDescription>
                        Autonomous resolutions vs predicted issues this week
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <ResponsiveContainer width="100%" height={300}>
                        <AreaChart data={data}>
                            <defs>
                                <linearGradient id="resolutions" x1="0" y1="0" x2="0" y2="1">
                                    <stop offset="5%" stopColor="#3b82f6" stopOpacity={0.3} />
                                    <stop offset="95%" stopColor="#3b82f6" stopOpacity={0} />
                                </linearGradient>
                                <linearGradient id="predicted" x1="0" y1="0" x2="0" y2="1">
                                    <stop offset="5%" stopColor="#8b5cf6" stopOpacity={0.3} />
                                    <stop offset="95%" stopColor="#8b5cf6" stopOpacity={0} />
                                </linearGradient>
                            </defs>
                            <XAxis
                                dataKey="name"
                                stroke="hsl(var(--muted-foreground))"
                                fontSize={12}
                                tickLine={false}
                                axisLine={false}
                            />
                            <YAxis
                                stroke="hsl(var(--muted-foreground))"
                                fontSize={12}
                                tickLine={false}
                                axisLine={false}
                            />
                            <Tooltip
                                contentStyle={{
                                    backgroundColor: "hsl(var(--background))",
                                    border: "1px solid hsl(var(--border))",
                                    borderRadius: "8px",
                                }}
                            />
                            <Area
                                type="monotone"
                                dataKey="predicted"
                                stroke="#8b5cf6"
                                fillOpacity={1}
                                fill="url(#predicted)"
                                strokeWidth={2}
                            />
                            <Area
                                type="monotone"
                                dataKey="resolutions"
                                stroke="#3b82f6"
                                fillOpacity={1}
                                fill="url(#resolutions)"
                                strokeWidth={2}
                            />
                        </AreaChart>
                    </ResponsiveContainer>
                    <div className="flex items-center justify-center gap-6 mt-4">
                        <div className="flex items-center gap-2">
                            <div className="w-3 h-3 rounded-full bg-blue-500" />
                            <span className="text-sm text-muted-foreground">Resolutions</span>
                        </div>
                        <div className="flex items-center gap-2">
                            <div className="w-3 h-3 rounded-full bg-purple-500" />
                            <span className="text-sm text-muted-foreground">Predicted</span>
                        </div>
                    </div>
                </CardContent>
            </Card>
        </motion.div>
    );
};

export default ResolutionChart;
