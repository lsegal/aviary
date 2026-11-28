# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.18'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.18/aviary_v1.0.18_darwin_arm64.tar.gz'
      sha256 '0cb8f4b7d22122a3e8d03cab938dc2c9f683c7956c54a60c279672454a8bd580'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.18/aviary_v1.0.18_darwin_amd64.tar.gz'
      sha256 '57a6f294b2ed64d2e4f0f88c1c85330268f4fb3952e7dc12cac18efcba0fd1cb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.18/aviary_v1.0.18_linux_arm64.tar.gz'
      sha256 '0af0c1c303779ccb89a26d66335b5a10fc5032d33553cd0629d6cd5937c4920d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.18/aviary_v1.0.18_linux_amd64.tar.gz'
      sha256 '3ebf7ff7c000bd3f44d5c854974566e023dedc0d40534e00d70a276594b5e5c6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
