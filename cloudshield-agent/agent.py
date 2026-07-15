import os
import psycopg2
from dotenv import load_dotenv
from langchain_aws import BedrockEmbeddings

load_dotenv(dotenv_path="../cloudshield-ingestion/.env")

def get_db_connection():
    db_url = os.getenv("DATABASE_URL")
    if not db_url:
        raise ValueError("DATABASE_URL is missing from environment")
    return psycopg2.connect(db_url)

def semantic_search(query_text: str, limit: int=2):
    """
    Converts a human question into a vector and pulls the most contextually
    relevant text chunks straight out of the pgvector database layer.
    """
    print(f"User Question: '{query_text}'")
    print(f"Generating mathematical query vector via Bedrock Titan V2....")

    embeddings_engine=BedrockEmbeddings(model_id="amazon.titan-embed-text-v2:0")
    query_vector=embeddings_engine.embed_query(query_text)

    conn = get_db_connection()
    try:
        with conn.cursor() as cur:
            search_query="""
                SELECT content, chunk_index, embedding <=> %s::vector AS distance
                FROM document_chunks
                ORDER_BY distance ASC
                LIMIT %s;
            """
            cur.execute(search_query,(str(query_vector), limit))
            results = cur.fetchall()

            print(f"Retrieved {len(results)} highly matching security context blocks:\n")
            for i, row in enumerate(results):
                content, chunk_idx, distance = row
                print(f"--- [Match #{i+1}] (Chunk Index: {chunk_idx}, Distance: {distance:.4f}) ---")
                print(f"{content.strip()}\n")
            return results
    except Exception as e:
        print(f"Vector search lookup failed: {e}")
    finally:
        conn.close()

if __name__ == "__main__":
    test_question = "What is the policy regarding firewall rules and SSH port 22 access?"

    try:
        semantic_search(test_question)
    except Exception as e:
        print(f"\n Execution is paused: {e}")
