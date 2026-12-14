# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.185'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.185/aviary_v1.0.185_darwin_arm64.tar.gz'
      sha256 '06338aea4c86a327698cc7d5466a377ebe61055f100b0a5c2f37a46782b37cf2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.185/aviary_v1.0.185_darwin_amd64.tar.gz'
      sha256 '5ff7b2a2c3797d846a1d57d054c39c33d419a558fdbec6ebc9a0c37e4dfd8a3f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.185/aviary_v1.0.185_linux_arm64.tar.gz'
      sha256 '22f5b3d8dab3c8692367de40846ff970582564018974ab1a4e11b066a6479733'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.185/aviary_v1.0.185_linux_amd64.tar.gz'
      sha256 '93e61573525de317c20ff7b25437cddba99e55f1f37a21344365763bcb53535a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
