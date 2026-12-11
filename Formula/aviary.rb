# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.154'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.154/aviary_v1.0.154_darwin_arm64.tar.gz'
      sha256 '3d82de474fabb959aa50d149391f298b879f0d5ded43bf468abe459b7c4b1520'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.154/aviary_v1.0.154_darwin_amd64.tar.gz'
      sha256 '0c5726b339241ba303bff2b1311379b068558fdcb2b1878703af67b884848b4b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.154/aviary_v1.0.154_linux_arm64.tar.gz'
      sha256 '04ec3004281dd357eb26b322540d87d57021443f2f5ae6f06bd0c178d5e51102'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.154/aviary_v1.0.154_linux_amd64.tar.gz'
      sha256 'f183f8b342d619929930508245565fc834b30e533becd48c29defaa2136fef3e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
