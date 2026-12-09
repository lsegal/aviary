# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.127'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.127/aviary_v1.0.127_darwin_arm64.tar.gz'
      sha256 '66e9840f0d1c8283650cc54955cb55c26ce15d52caf7aa0f90c2bd176549ac00'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.127/aviary_v1.0.127_darwin_amd64.tar.gz'
      sha256 'af27ec064177b1ca25ac438c336aeed42e0aabb3b968d4edbd872b6038143517'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.127/aviary_v1.0.127_linux_arm64.tar.gz'
      sha256 '98778f24d28887a075b52c9576b41bf9a1da1336887f473084aaad9aa81f11d8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.127/aviary_v1.0.127_linux_amd64.tar.gz'
      sha256 'f290e28eaa03421ac9f32264954985a72e6e29aa692f12846fadfbc3a52a5cb9'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
