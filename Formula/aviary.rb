# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.370'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.370/aviary_v1.0.370_darwin_arm64.tar.gz'
      sha256 '3333896681f91e10d0224302b7e9f697ed28254341c956173b1e9f002f106fd8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.370/aviary_v1.0.370_darwin_amd64.tar.gz'
      sha256 'f7390591144670d38f17f04f4e1086ddfde141f22c086a4ebde6fa0325adac40'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.370/aviary_v1.0.370_linux_arm64.tar.gz'
      sha256 'da9dd12526eafef826e59dbf80e653204caab38c234d3ec1b71de95e0bfc6d05'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.370/aviary_v1.0.370_linux_amd64.tar.gz'
      sha256 '8b65574bb7243b472e52a13ef1748ce908b0820660fd884e9bca05fa867ddb40'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
