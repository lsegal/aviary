# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.275'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.275/aviary_v1.0.275_darwin_arm64.tar.gz'
      sha256 'c4e2e4d5d209d97a7fbbfa62bef35669986cc22d704d945f29eff31ec69bdde9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.275/aviary_v1.0.275_darwin_amd64.tar.gz'
      sha256 'eb0409c6b310a559f3cb659c9c1f2e4fde69538f2d237caf7b0fe08e5eb5085f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.275/aviary_v1.0.275_linux_arm64.tar.gz'
      sha256 'b44ce7f39fc277414f46ba3a27f5a62f2ed4c91be3fbd868c47bec29ad631775'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.275/aviary_v1.0.275_linux_amd64.tar.gz'
      sha256 'f55cfbbf56f3cf181ef0240bd83171eb693bddde5a3aa0e0eae802f234b11db7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
