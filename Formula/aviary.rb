# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.38'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.38/aviary_v1.0.38_darwin_arm64.tar.gz'
      sha256 '1d7983bbc0e21ca0a9ab7fde82b40e87d8336427b2518d7eb386dd10ba237497'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.38/aviary_v1.0.38_darwin_amd64.tar.gz'
      sha256 'a74c98e86a59785daaece011dda560c08cf6366d5dd2ab84f2246ae48f233c49'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.38/aviary_v1.0.38_linux_arm64.tar.gz'
      sha256 '1a47cd33356fd8d8fcb7f82879d2bc20e9609f400f7fa190e067410e86672341'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.38/aviary_v1.0.38_linux_amd64.tar.gz'
      sha256 '7ee60865d083af9fa3c7d505b4c58e5049840e33214ea5a1bd6f6fac2f678c91'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
