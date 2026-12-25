const express = require("express");
const app = express();
app.get("/api/users/:id", (req, res) => res.json({}));
app.post("/api/orders", (req, res) => res.json({}));
