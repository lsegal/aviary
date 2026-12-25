# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.303'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.303/aviary_v1.0.303_darwin_arm64.tar.gz'
      sha256 '0a93e1500b582a3e9b0eb8f2a5f230b08ad0fef6c288e69caa2ef0e073a26cee'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.303/aviary_v1.0.303_darwin_amd64.tar.gz'
      sha256 '8d38a077a610dcd2e0486c16da23c709dcbfc2346cfc36e6a463095d44c82d1b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.303/aviary_v1.0.303_linux_arm64.tar.gz'
      sha256 '657e3f8d7f886aee8eeda0861042f43ca2597bf20ab82627fdaa3c9fe1fbfe36'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.303/aviary_v1.0.303_linux_amd64.tar.gz'
      sha256 '44dc58e63f821bea09d316d98ff8a37e94060117e8a78eb624662e805bf4d129'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
