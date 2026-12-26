-- Http.Client in a native program: http.client.go


external exchange : String -> String -> [(String, String)] -> String -> Int -> Result (Int, [(String, String)], String) String
