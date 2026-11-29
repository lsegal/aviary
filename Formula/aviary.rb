# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.25'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.25/aviary_v1.0.25_darwin_arm64.tar.gz'
      sha256 '5c9ba9216794ad7be8b9c1fb209edfa7db84143d96a78626f0d2ddfc1a4bd649'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.25/aviary_v1.0.25_darwin_amd64.tar.gz'
      sha256 '494052ae6b62837d6bc1cfc22329223cfb6ba96e152a2f645dd0957c16f6a1bb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.25/aviary_v1.0.25_linux_arm64.tar.gz'
      sha256 '1840d70288c37385a43b40eaa975b674ff3cffd4a36b88c5319af5ec2188f59a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.25/aviary_v1.0.25_linux_amd64.tar.gz'
      sha256 '50bd760d8639097cb17d3995692232563dad2a0f2034fd9591850933cacd30b8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
