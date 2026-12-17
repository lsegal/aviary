# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.202'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.202/aviary_v1.0.202_darwin_arm64.tar.gz'
      sha256 '3d93e6dd8b7df65f6971d5c946bfd4114dba76fa84256dae1e908b1be75fcb2b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.202/aviary_v1.0.202_darwin_amd64.tar.gz'
      sha256 '96df3e951aed03820a0d9b55796603a8f47bdf3a3ff89dd63d56be9e9c4efb5d'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.202/aviary_v1.0.202_linux_arm64.tar.gz'
      sha256 '45bb8a7cb56e3237e762d0fad082395ab6c4c6801520c9f19cc0b881f70c9232'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.202/aviary_v1.0.202_linux_amd64.tar.gz'
      sha256 'd4c8e3e1674dd20bca423cf8c4e56812dc9de21e70302915710a9aab08f9745a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
